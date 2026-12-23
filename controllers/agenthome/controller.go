// Package agenthome serves the agents with their homes, memory files and skills.
package agenthome

import (
	"errors"
	"net/url"
	"strconv"

	"telebrain/application/agenthome/command"
	"telebrain/application/agenthome/query"
	"telebrain/controllers/agenthome/dto"
	"telebrain/controllers/handler"
	"telebrain/domain/agenthome"

	errorpkg "pkg/error"

	"github.com/gofiber/fiber/v3"
)

// Controller handles /settings/api/agents.
type Controller struct {
	agents     *query.Agents
	saveMemory *command.SaveMemory
	skills     *command.ManageSkills
}

// NewController creates the controller.
func NewController(agents *query.Agents, saveMemory *command.SaveMemory, skills *command.ManageSkills) *Controller {
	return &Controller{agents: agents, saveMemory: saveMemory, skills: skills}
}

// List returns every stored agent.
func (controller *Controller) List(req *handler.EmptyRequest) (dto.ListResponse, error) {
	listed, err := controller.agents.List(req.Ctx.Context())
	if err != nil {
		return dto.ListResponse{}, describe(err, "讀取 agent 清單失敗")
	}
	response := dto.ListResponse{OK: true, Agents: make([]dto.Agent, 0, len(listed))}
	for _, agent := range listed {
		response.Agents = append(response.Agents, dto.Agent{
			ID: agent.ID, Name: agent.Name, HomeDir: agent.HomeDir, Home: agent.Home, DefaultHome: agent.DefaultHome,
			Projects: agent.Projects, GitignoreWarning: agent.GitignoreWarning,
		})
	}
	return response, nil
}

// Memory returns the memory file of the agent of the id path parameter.
func (controller *Controller) Memory(req *handler.EmptyRequest) (dto.MemoryResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.MemoryResponse{}, err
	}
	content, err := controller.agents.Memory(req.Ctx.Context(), id)
	if err != nil {
		return dto.MemoryResponse{}, describe(err, "讀取記憶檔失敗")
	}
	return dto.MemoryResponse{OK: true, Content: content}, nil
}

// SaveMemory replaces the memory file of the agent of the id path parameter.
func (controller *Controller) SaveMemory(req *handler.BodyRequest[dto.SaveMemoryRequest]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	if req.Body.Content == nil {
		return errorpkg.ErrInvalidParameter.Err().WithMessage("缺少 content")
	}
	if err := controller.saveMemory.Handle(req.Ctx.Context(), id, *req.Body.Content); err != nil {
		return describe(err, "寫入記憶檔失敗")
	}
	return req.Ctx.JSON(dto.OKResponse{OK: true})
}

// Skills returns the skills in the home of the agent of the id path parameter.
func (controller *Controller) Skills(req *handler.EmptyRequest) (dto.SkillsResponse, error) {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return dto.SkillsResponse{}, err
	}
	skills, err := controller.agents.Skills(req.Ctx.Context(), id)
	if err != nil {
		return dto.SkillsResponse{}, describe(err, "讀取 skill 清單失敗")
	}
	response := dto.SkillsResponse{OK: true, Skills: make([]dto.Skill, 0, len(skills))}
	for _, skill := range skills {
		response.Skills = append(response.Skills, toSkill(skill))
	}
	return response, nil
}

// CreateSkill adds a skill to the home of the agent.
func (controller *Controller) CreateSkill(req *handler.BodyRequest[dto.SaveSkillRequest]) error {
	id, err := idParameter(req.Ctx)
	if err != nil {
		return err
	}
	skill, err := controller.skills.Create(req.Ctx.Context(), id, agenthome.SkillDraft(req.Body))
	if err != nil {
		return describe(err, "新增 skill 失敗")
	}
	return req.Ctx.JSON(dto.SkillResponse{OK: true, Skill: toSkill(skill)})
}

// Skill returns one skill with its body.
func (controller *Controller) Skill(req *handler.EmptyRequest) (dto.SkillFileResponse, error) {
	id, ref, err := skillParameters(req.Ctx)
	if err != nil {
		return dto.SkillFileResponse{}, err
	}
	file, err := controller.agents.Skill(req.Ctx.Context(), id, ref)
	if err != nil {
		return dto.SkillFileResponse{}, describe(err, "讀取 skill 失敗")
	}
	return dto.SkillFileResponse{OK: true, Skill: toSkill(file.Skill), Body: file.Body}, nil
}

// SaveSkill writes one skill.
func (controller *Controller) SaveSkill(req *handler.BodyRequest[dto.SaveSkillRequest]) error {
	id, ref, err := skillParameters(req.Ctx)
	if err != nil {
		return err
	}
	skill, err := controller.skills.Save(req.Ctx.Context(), id, ref, agenthome.SkillDraft(req.Body))
	if err != nil {
		return describe(err, "儲存 skill 失敗")
	}
	return req.Ctx.JSON(dto.SkillResponse{OK: true, Skill: toSkill(skill)})
}

// DeleteSkill removes one skill.
func (controller *Controller) DeleteSkill(req *handler.EmptyRequest) (dto.OKResponse, error) {
	id, ref, err := skillParameters(req.Ctx)
	if err != nil {
		return dto.OKResponse{}, err
	}
	if err := controller.skills.Delete(req.Ctx.Context(), id, ref); err != nil {
		return dto.OKResponse{}, describe(err, "刪除 skill 失敗")
	}
	return dto.OKResponse{OK: true}, nil
}

func toSkill(skill agenthome.Skill) dto.Skill {
	return dto.Skill{Root: string(skill.Ref.Root), Folder: skill.Ref.Folder, Name: skill.Name, Description: skill.Description, Path: skill.Path}
}

// skillParameters are the agent id and the skill of the path; the folder is percent encoded.
func skillParameters(ctx fiber.Ctx) (int64, agenthome.SkillRef, error) {
	id, err := idParameter(ctx)
	if err != nil {
		return 0, agenthome.SkillRef{}, err
	}
	folder, err := url.PathUnescape(ctx.Params("folder"))
	if err != nil {
		return 0, agenthome.SkillRef{}, errorpkg.ErrInvalidParameter.Err().WithMessage("skill 資料夾名稱無法解析")
	}
	return id, agenthome.SkillRef{Root: agenthome.SkillRoot(ctx.Params("root")), Folder: folder}, nil
}

func idParameter(ctx fiber.Ctx) (int64, error) {
	id, err := strconv.ParseInt(ctx.Params("id"), 10, 64)
	if err != nil {
		return 0, errorpkg.ErrInvalidParameter.Err().WithMessage("id 須為整數")
	}
	return id, nil
}

// describe maps a failure to the error the console shows; unexpected failures answer failedMessage.
func describe(err error, failedMessage string) error {
	switch {
	case errors.Is(err, agenthome.ErrUnknownAgent):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到這個 agent")
	case errors.Is(err, agenthome.ErrMemoryTooLarge):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("記憶檔超過 64 KB 上限")
	case errors.Is(err, agenthome.ErrMemoryOutside):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("記憶檔連到家以外的位置，不能在這裡讀寫")
	case errors.Is(err, agenthome.ErrHomeMissing):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("這個 agent 的家不存在，請先到 Agent 頁修正")
	case errors.Is(err, agenthome.ErrUnknownSkill):
		return errorpkg.ErrNotFound.Err().WithMessage("找不到這個 skill")
	case errors.Is(err, agenthome.ErrSkillName):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("名稱只能用小寫字母、數字與連字號，1 到 %d 個字", agenthome.MaxSkillNameChars)
	case errors.Is(err, agenthome.ErrSkillExists):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("已經有同名的 skill")
	case errors.Is(err, agenthome.ErrSkillTooLarge):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("SKILL.md 超過 64 KB 上限")
	case errors.Is(err, agenthome.ErrSkillOutside):
		return errorpkg.ErrInvalidParameter.Err().WithMessage("這個 skill 連到家以外的位置，不能在這裡讀寫")
	default:
		return errorpkg.ErrUnknown.Err().WithMessage("%s", failedMessage).WithCause(err)
	}
}
