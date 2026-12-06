package migrate

import "telebrain/cmd/rdbms/migrate/files"

// versions lists every migration in creation order; `rdbms make` appends new entries.
var versions = []Version{
	{ID: 1795181508, Func: &files.Migrate1795181508{}, DependsOn: []int64{}},
	{ID: 1795181509, Func: &files.Migrate1795181509{}, DependsOn: []int64{1795181508}},
	{ID: 1795181510, Func: &files.Migrate1795181510{}, DependsOn: []int64{1795181508}},
	{ID: 1795181511, Func: &files.Migrate1795181511{}, DependsOn: []int64{1795181509, 1795181510}},
	{ID: 1795181512, Func: &files.Migrate1795181512{}, DependsOn: []int64{1795181511}},
	{ID: 1795181513, Func: &files.Seeder1795181513{}, DependsOn: []int64{1795181509, 1795181512}},
	{ID: 1795181514, Func: &files.Seeder1795181514{}, DependsOn: []int64{1795181509}},
	{ID: 1795181515, Func: &files.Migrate1795181515{}, DependsOn: []int64{1795181512, 1795181513}},
	{ID: 1795181516, Func: &files.Migrate1795181516{}, DependsOn: []int64{1795181508}},
	{ID: 1795181517, Func: &files.Migrate1795181517{}, DependsOn: []int64{1795181515, 1795181516}},
	{ID: 1795273605, Func: &files.Migrate1795273605{}, DependsOn: []int64{1795181517}},
	{ID: 1795285444, Func: &files.Migrate1795285444{}, DependsOn: []int64{1795273605}},
	{ID: 1795295196, Func: &files.Migrate1795295196{}, DependsOn: []int64{1795285444}},
	{ID: 1795298524, Func: &files.Migrate1795298524{}, DependsOn: []int64{1795295196}},
	{ID: 1795328502, Func: &files.Migrate1795328502{}, DependsOn: []int64{1795298524}},
	{ID: 1795352965, Func: &files.Migrate1795352965{}, DependsOn: []int64{1795328502}},
	{ID: 1795585952, Func: &files.Migrate1795585952{}, DependsOn: []int64{1795352965}},
	{ID: 1795687700, Func: &files.Migrate1795687700{}, DependsOn: []int64{1795585952}},
	{ID: 1795850875, Func: &files.Migrate1795850875{}, DependsOn: []int64{1795687700}},
	{ID: 1796129152, Func: &files.Migrate1796129152{}, DependsOn: []int64{1795850875}},
	{ID: 1796132200, Func: &files.Migrate1796132200{}, DependsOn: []int64{1796129152}},
	{ID: 1796173624, Func: &files.Migrate1796173624{}, DependsOn: []int64{1796132200}},
	{ID: 1796195085, Func: &files.Migrate1796195085{}, DependsOn: []int64{1796173624}},
	{ID: 1796259000, Func: &files.Migrate1796259000{}, DependsOn: []int64{1796195085}},
	{ID: 1796306460, Func: &files.Migrate1796306460{}, DependsOn: []int64{1796259000}},
	{ID: 1796312000, Func: &files.Migrate1796312000{}, DependsOn: []int64{1796306460}},
	{ID: 1796316000, Func: &files.Migrate1796316000{}, DependsOn: []int64{1796312000}},
	{ID: 1796450000, Func: &files.Migrate1796450000{}, DependsOn: []int64{1796316000}},
	{ID: 1796480000, Func: &files.Migrate1796480000{}, DependsOn: []int64{1796450000}},
	{ID: 1796520000, Func: &files.Migrate1796520000{}, DependsOn: []int64{1796480000}},
	{ID: 1796540000, Func: &files.Migrate1796540000{}, DependsOn: []int64{1796520000}},
	{ID: 1796560000, Func: &files.Migrate1796560000{}, DependsOn: []int64{1796540000}},
}
