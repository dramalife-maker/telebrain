package usage

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"time"

	agentdomain "telebrain/domain/agent"

	"pkg/taipei"
)

// Range is the period the console shows.
type Range string

// Ranges of the console.
const (
	RangeToday Range = "today"
	Range7d    Range = "7d"
	Range30d   Range = "30d"
)

// ParseRange is the range text names; anything else is Range7d.
func ParseRange(text string) Range {
	switch Range(text) {
	case RangeToday, Range30d:
		return Range(text)
	default:
		return Range7d
	}
}

// Start is the beginning of the range that holds now, at 00:00 Taiwan time.
func (period Range) Start(now time.Time) time.Time {
	local := taipei.In(now)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, taipei.Location)
	switch period {
	case RangeToday:
		return midnight
	case Range30d:
		return midnight.AddDate(0, 0, -29)
	default:
		return midnight.AddDate(0, 0, -6)
	}
}

// Stat is the totals of a group of runs. AvgDurationMS averages the successful runs, nil when none succeeded;
// Tokens sums the reported runs and Unreported counts the others.
type Stat struct {
	Runs          int64
	Failed        int64
	ToolCalls     int64
	AvgDurationMS *int64
	Tokens        Tokens
	Reported      int64
	Unreported    int64
}

// TokensTotal is the total tokens of the reported runs; nil when every run is unreported.
func (stat Stat) TokensTotal() *int64 {
	if stat.Reported == 0 {
		return nil
	}
	total := stat.Tokens.Total
	return &total
}

type accumulator struct {
	Stat
	succeeded  int64
	durationMS int64
}

func (sum *accumulator) add(run Run) {
	sum.Runs++
	sum.ToolCalls += run.ToolCalls
	if run.OK {
		sum.succeeded++
		sum.durationMS += run.DurationMS
	} else {
		sum.Failed++
	}
	if run.Reported() {
		sum.Reported++
		sum.Tokens.add(run.Tokens())
	} else {
		sum.Unreported++
	}
}

func (sum *accumulator) stat() Stat {
	stat := sum.Stat
	if sum.succeeded > 0 {
		average := sum.durationMS / sum.succeeded
		stat.AvgDurationMS = &average
	}
	return stat
}

// Source is the runs of one use: a kind, or one agent schedule.
type Source struct {
	Key   string
	Kind  string
	Label string
	Stat
}

// Backend is the runs of one agent and model.
type Backend struct {
	Agent string
	Model string
	Stat
}

// Point is the runs of one hour (today) or one day.
type Point struct {
	Bucket string
	Stat
}

// Summary is what the console shows of a range.
type Summary struct {
	Range    Range
	Since    time.Time
	Totals   Stat
	Sources  []Source
	Backends []Backend
	Series   []Point
}

// Summarize totals runs over the range that holds now. Runs outside it are left out; times are read in Taiwan time.
// Sources and backends are ordered by runs, most first; a schedule is labelled with its latest title in the range.
// The series has one point per hour of today through the current hour, or one per day through today.
func Summarize(runs []Run, period Range, now time.Time) Summary {
	since := period.Start(now)
	local := taipei.In(now)
	var totals accumulator
	sources := map[string]*accumulator{}
	sourceInfo := map[string]Source{}
	backends := map[[2]string]*accumulator{}
	buckets, bucketOf := seriesBuckets(period, since, local)
	points := make([]accumulator, len(buckets))
	for _, run := range runs {
		ended := taipei.In(run.EndedAt)
		if ended.Before(since) || ended.After(local) {
			continue
		}
		totals.add(run)
		key, info := sourceOf(run)
		if _, found := sources[key]; !found {
			sources[key] = &accumulator{}
		}
		sources[key].add(run)
		sourceInfo[key] = info
		backendKey := [2]string{run.Agent, run.Model}
		if _, found := backends[backendKey]; !found {
			backends[backendKey] = &accumulator{}
		}
		backends[backendKey].add(run)
		if index, found := bucketOf(ended); found {
			points[index].add(run)
		}
	}
	summary := Summary{Range: period, Since: since, Totals: totals.stat()}
	for key, sum := range sources {
		info := sourceInfo[key]
		info.Stat = sum.stat()
		summary.Sources = append(summary.Sources, info)
	}
	slices.SortFunc(summary.Sources, func(left, right Source) int {
		return cmp.Or(cmp.Compare(right.Runs, left.Runs), cmp.Compare(left.Key, right.Key))
	})
	for key, sum := range backends {
		summary.Backends = append(summary.Backends, Backend{Agent: key[0], Model: key[1], Stat: sum.stat()})
	}
	slices.SortFunc(summary.Backends, func(left, right Backend) int {
		return cmp.Or(cmp.Compare(right.Runs, left.Runs), cmp.Compare(left.Agent, right.Agent), cmp.Compare(left.Model, right.Model))
	})
	for index, bucket := range buckets {
		summary.Series = append(summary.Series, Point{Bucket: bucket, Stat: points[index].stat()})
	}
	return summary
}

// seriesBuckets is the bucket names of the range and the bucket index of a Taiwan time in it.
func seriesBuckets(period Range, since, now time.Time) ([]string, func(time.Time) (int, bool)) {
	var buckets []string
	if period == RangeToday {
		for hour := 0; hour <= now.Hour(); hour++ {
			buckets = append(buckets, fmt.Sprintf("%02d:00", hour))
		}
		return buckets, func(at time.Time) (int, bool) { return at.Hour(), at.Hour() < len(buckets) }
	}
	index := map[string]int{}
	for day := since; !day.After(now); day = day.AddDate(0, 0, 1) {
		index[day.Format(time.DateOnly)] = len(buckets)
		buckets = append(buckets, day.Format(time.DateOnly))
	}
	return buckets, func(at time.Time) (int, bool) {
		position, found := index[at.Format(time.DateOnly)]
		return position, found
	}
}

// sourceOf is the key of the use of run and its source without totals.
func sourceOf(run Run) (string, Source) {
	if run.Kind == string(agentdomain.RunSchedule) && run.ScheduleID != nil {
		title := ""
		if run.ScheduleTitle != nil {
			title = *run.ScheduleTitle
		}
		id := strconv.FormatInt(*run.ScheduleID, 10)
		return "schedule:" + id, Source{Key: "schedule:" + id, Kind: run.Kind, Label: ScheduleLabel(*run.ScheduleID, title)}
	}
	return run.Kind, Source{Key: run.Kind, Kind: run.Kind, Label: KindLabel(run.Kind)}
}
