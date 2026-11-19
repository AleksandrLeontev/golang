package httpapi

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"golang/internal/agent"
	"golang/internal/auth"
	"golang/internal/db/dbgen"
	"golang/internal/queue"
)

func (server *Server) adminHomePage(context *gin.Context) {
	context.Redirect(http.StatusSeeOther, "/agent/admin/queues")
}

func (server *Server) adminQueuesPage(context *gin.Context) {
	queues, err := server.queues.ListQueues(context.Request.Context())
	if err != nil {
		server.renderAdminError(context, "Очереди", "queues", "Не удалось загрузить очереди")
		return
	}
	data := adminTemplateData(context, "Очереди", "queues")
	data["queues"] = queues
	data["notice"] = adminNotice(context)
	context.HTML(http.StatusOK, "admin_queues.html", data)
}

func (server *Server) adminQueueNewPage(context *gin.Context) {
	server.renderAdminQueueForm(context, http.StatusOK, 0, "", nil, nil, "")
}

func (server *Server) adminQueueEditPage(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	queueDetails, err := server.queues.GetQueue(context.Request.Context(), id)
	if errors.Is(err, queue.ErrNotFound) {
		context.Redirect(http.StatusSeeOther, "/agent/admin/queues?notice=missing")
		return
	}
	if err != nil {
		server.renderAdminError(context, "Редактирование очереди", "queues", "Не удалось загрузить очередь")
		return
	}
	server.renderAdminQueueForm(
		context,
		http.StatusOK,
		id,
		queueDetails.Queue.Name,
		tagIDs(queueDetails.Tags),
		agentIDs(queueDetails.Agents),
		"",
	)
}

func (server *Server) adminQueueCreate(context *gin.Context) {
	server.saveAdminQueue(context, 0)
}

func (server *Server) adminQueueUpdate(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	server.saveAdminQueue(context, id)
}

func (server *Server) saveAdminQueue(context *gin.Context, id int64) {
	name := strings.TrimSpace(context.PostForm("name"))
	selectedTags := parseIDs(context.PostFormArray("tag_ids"))
	selectedAgents := parseIDs(context.PostFormArray("agent_ids"))
	if name == "" {
		server.renderAdminQueueForm(context, http.StatusUnprocessableEntity, id, name, selectedTags, selectedAgents, "Введите название очереди")
		return
	}
	_, err := server.queues.SaveQueue(context.Request.Context(), id, name, selectedTags, selectedAgents)
	if errors.Is(err, queue.ErrNameTaken) {
		server.renderAdminQueueForm(context, http.StatusConflict, id, name, selectedTags, selectedAgents, "Очередь с таким названием уже существует")
		return
	}
	if err != nil {
		server.renderAdminQueueForm(context, http.StatusInternalServerError, id, name, selectedTags, selectedAgents, "Не удалось сохранить очередь")
		return
	}
	notice := "created"
	if id != 0 {
		notice = "updated"
	}
	context.Redirect(http.StatusSeeOther, "/agent/admin/queues?notice="+notice)
}

func (server *Server) adminQueueDelete(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	if err := server.queues.DeleteQueue(context.Request.Context(), id); err != nil {
		context.Redirect(http.StatusSeeOther, "/agent/admin/queues?notice=missing")
		return
	}
	context.Redirect(http.StatusSeeOther, "/agent/admin/queues?notice=deleted")
}

func (server *Server) renderAdminQueueForm(
	context *gin.Context,
	status int,
	id int64,
	name string,
	selectedTagIDs []int64,
	selectedAgentIDs []int64,
	errorMessage string,
) {
	tags, err := server.queues.ListTags(context.Request.Context())
	if err != nil {
		server.renderAdminError(context, "Очередь", "queues", "Не удалось загрузить теги")
		return
	}
	agents, err := server.agents.List(context.Request.Context())
	if err != nil {
		server.renderAdminError(context, "Очередь", "queues", "Не удалось загрузить агентов")
		return
	}
	data := adminTemplateData(context, "Очередь", "queues")
	data["queueID"] = id
	data["name"] = name
	data["tags"] = tags
	data["agents"] = agents
	data["selectedTags"] = idSet(selectedTagIDs)
	data["selectedAgents"] = idSet(selectedAgentIDs)
	data["error"] = errorMessage
	data["isEdit"] = id != 0
	context.HTML(status, "admin_queue_form.html", data)
}

func (server *Server) adminTagsPage(context *gin.Context) {
	tags, err := server.queues.ListTags(context.Request.Context())
	if err != nil {
		server.renderAdminError(context, "Теги", "tags", "Не удалось загрузить теги")
		return
	}
	data := adminTemplateData(context, "Теги", "tags")
	data["tags"] = tags
	data["notice"] = adminNotice(context)
	context.HTML(http.StatusOK, "admin_tags.html", data)
}

func (server *Server) adminTagNewPage(context *gin.Context) {
	server.renderAdminTagForm(context, http.StatusOK, 0, "", nil, "")
}

func (server *Server) adminTagEditPage(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	tagDetails, err := server.queues.GetTag(context.Request.Context(), id)
	if errors.Is(err, queue.ErrNotFound) {
		context.Redirect(http.StatusSeeOther, "/agent/admin/tags?notice=missing")
		return
	}
	if err != nil {
		server.renderAdminError(context, "Редактирование тега", "tags", "Не удалось загрузить тег")
		return
	}
	server.renderAdminTagForm(context, http.StatusOK, id, tagDetails.Tag.Name, tagDetails.Attributes, "")
}

func (server *Server) adminTagCreate(context *gin.Context) {
	server.saveAdminTag(context, 0)
}

func (server *Server) adminTagUpdate(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	server.saveAdminTag(context, id)
}

func (server *Server) saveAdminTag(context *gin.Context, id int64) {
	name := strings.TrimSpace(context.PostForm("name"))
	attributes := attributesFromForm(context)
	if name == "" {
		server.renderAdminTagForm(context, http.StatusUnprocessableEntity, id, name, generatedAttributes(attributes), "Введите название тега")
		return
	}
	_, err := server.queues.SaveTag(context.Request.Context(), id, name, attributes)
	if errors.Is(err, queue.ErrAttributesRequired) {
		server.renderAdminTagForm(context, http.StatusUnprocessableEntity, id, name, generatedAttributes(attributes), "Выберите хотя бы один атрибут")
		return
	}
	if errors.Is(err, queue.ErrInvalidAttribute) {
		server.renderAdminTagForm(context, http.StatusUnprocessableEntity, id, name, generatedAttributes(attributes), "Заполните значения всех выбранных атрибутов")
		return
	}
	if errors.Is(err, queue.ErrNameTaken) {
		server.renderAdminTagForm(context, http.StatusConflict, id, name, generatedAttributes(attributes), "Тег с таким названием уже существует")
		return
	}
	if err != nil {
		server.renderAdminTagForm(context, http.StatusInternalServerError, id, name, generatedAttributes(attributes), "Не удалось сохранить тег")
		return
	}
	notice := "created"
	if id != 0 {
		notice = "updated"
	}
	context.Redirect(http.StatusSeeOther, "/agent/admin/tags?notice="+notice)
}

func (server *Server) adminTagDelete(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	if err := server.queues.DeleteTag(context.Request.Context(), id); err != nil {
		context.Redirect(http.StatusSeeOther, "/agent/admin/tags?notice=missing")
		return
	}
	context.Redirect(http.StatusSeeOther, "/agent/admin/tags?notice=deleted")
}

func (server *Server) renderAdminTagForm(
	context *gin.Context,
	status int,
	id int64,
	name string,
	attributes []dbgen.TagAttribute,
	errorMessage string,
) {
	attributeValues := make(map[string]string)
	for _, attribute := range attributes {
		attributeValues[string(attribute.Attribute)] = attribute.Value
	}
	data := adminTemplateData(context, "Тег", "tags")
	data["tagID"] = id
	data["name"] = name
	data["attributes"] = attributeValues
	data["error"] = errorMessage
	data["isEdit"] = id != 0
	context.HTML(status, "admin_tag_form.html", data)
}

func (server *Server) adminAgentsPage(context *gin.Context) {
	server.renderAdminAgents(context, http.StatusOK, "", "")
}

func (server *Server) adminAgentCreate(context *gin.Context) {
	email := strings.TrimSpace(context.PostForm("email"))
	password := context.PostForm("password")
	role := context.PostForm("role")
	parsedAddress, parseErr := mail.ParseAddress(email)
	if parseErr != nil || parsedAddress.Address != email {
		server.renderAdminAgents(context, http.StatusUnprocessableEntity, email, "Введите корректный email")
		return
	}
	if len(password) < 8 || !agent.ValidRole(role) {
		server.renderAdminAgents(context, http.StatusUnprocessableEntity, email, "Пароль должен быть не короче 8 символов, а роль — agent или admin")
		return
	}
	passwordHash, err := auth.HashPassword(password)
	if err != nil {
		server.renderAdminAgents(context, http.StatusInternalServerError, email, "Не удалось создать агента")
		return
	}
	_, err = server.agents.Create(context.Request.Context(), email, passwordHash, dbgen.AgentRole(role))
	if errors.Is(err, agent.ErrEmailTaken) {
		server.renderAdminAgents(context, http.StatusConflict, email, "Агент с таким email уже существует")
		return
	}
	if err != nil {
		server.renderAdminAgents(context, http.StatusInternalServerError, email, "Не удалось создать агента")
		return
	}
	context.Redirect(http.StatusSeeOther, "/agent/admin/agents?notice=created")
}

func (server *Server) adminAgentChangeRole(context *gin.Context) {
	id, ok := parseID(context)
	if !ok {
		return
	}
	role := dbgen.AgentRole(context.PostForm("role"))
	_, err := server.agents.ChangeRole(context.Request.Context(), currentAgentID(context), id, role)
	if errors.Is(err, agent.ErrCannotChangeOwnRole) {
		context.Redirect(http.StatusSeeOther, "/agent/admin/agents?notice=own-role")
		return
	}
	if err != nil {
		context.Redirect(http.StatusSeeOther, "/agent/admin/agents?notice=error")
		return
	}
	context.Redirect(http.StatusSeeOther, "/agent/admin/agents?notice=role-updated")
}

func (server *Server) renderAdminAgents(context *gin.Context, status int, email, errorMessage string) {
	agents, err := server.agents.List(context.Request.Context())
	if err != nil {
		server.renderAdminError(context, "Агенты", "agents", "Не удалось загрузить агентов")
		return
	}
	data := adminTemplateData(context, "Агенты", "agents")
	data["agents"] = agents
	data["email"] = email
	data["error"] = errorMessage
	data["notice"] = adminNotice(context)
	data["currentAgentID"] = currentAgentID(context)
	context.HTML(status, "admin_agents.html", data)
}

func (server *Server) renderAdminError(context *gin.Context, title, active, message string) {
	data := adminTemplateData(context, title, active)
	data["error"] = message
	context.HTML(http.StatusInternalServerError, "admin_error.html", data)
}

func adminTemplateData(context *gin.Context, title, active string) gin.H {
	return gin.H{
		"title":   title,
		"agent":   currentAdminAgent(context),
		"active":  active,
		"isAdmin": true,
		"wide":    true,
	}
}

func adminNotice(context *gin.Context) string {
	switch context.Query("notice") {
	case "created":
		return "Создано"
	case "updated":
		return "Изменения сохранены"
	case "deleted":
		return "Удалено"
	case "role-updated":
		return "Роль агента изменена"
	case "own-role":
		return "Нельзя изменить собственную роль"
	case "missing":
		return "Запись не найдена"
	case "error":
		return "Не удалось выполнить операцию"
	default:
		return ""
	}
}

func attributesFromForm(context *gin.Context) []queue.Attribute {
	attributes := make([]queue.Attribute, 0, 3)
	for _, code := range []dbgen.TagAttributeCode{
		dbgen.TagAttributeCodeTitle,
		dbgen.TagAttributeCodeDescription,
		dbgen.TagAttributeCodePriority,
	} {
		codeName := string(code)
		if context.PostForm("include_"+codeName) != "" {
			attributes = append(attributes, queue.Attribute{Code: code, Value: context.PostForm(codeName + "_value")})
		}
	}
	return attributes
}

func generatedAttributes(attributes []queue.Attribute) []dbgen.TagAttribute {
	result := make([]dbgen.TagAttribute, 0, len(attributes))
	for _, attribute := range attributes {
		result = append(result, dbgen.TagAttribute{Attribute: attribute.Code, Value: attribute.Value})
	}
	return result
}

func tagIDs(tags []dbgen.Tag) []int64 {
	ids := make([]int64, 0, len(tags))
	for _, tag := range tags {
		ids = append(ids, tag.ID)
	}
	return ids
}

func agentIDs(agents []dbgen.Agent) []int64 {
	ids := make([]int64, 0, len(agents))
	for _, agent := range agents {
		ids = append(ids, agent.ID)
	}
	return ids
}

func idSet(ids []int64) map[int64]bool {
	set := make(map[int64]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

func parseIDs(values []string) []int64 {
	ids := make([]int64, 0, len(values))
	for _, value := range values {
		id, err := strconv.ParseInt(value, 10, 64)
		if err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}
