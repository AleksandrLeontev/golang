package queue

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang/internal/db/dbgen"
)

var (
	ErrNotFound           = errors.New("queue system entity not found")
	ErrNameTaken          = errors.New("name already exists")
	ErrAttributesRequired = errors.New("at least one attribute is required")
	ErrInvalidAttribute   = errors.New("invalid tag attribute")
)

type Attribute struct {
	Code  dbgen.TagAttributeCode
	Value string
}

type TagDetails struct {
	Tag        dbgen.Tag
	Attributes []dbgen.TagAttribute
}

type QueueDetails struct {
	Queue  dbgen.Queue
	Tags   []dbgen.Tag
	Agents []dbgen.Agent
}

type Store struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool, queries: dbgen.New(pool)}
}

func (store *Store) ListTags(context context.Context) ([]TagDetails, error) {
	tags, err := store.queries.ListTags(context)
	if err != nil {
		return nil, err
	}
	attributes, err := store.queries.ListAllTagAttributes(context)
	if err != nil {
		return nil, err
	}
	attributesByTag := make(map[int64][]dbgen.TagAttribute)
	for _, attribute := range attributes {
		attributesByTag[attribute.TagID] = append(attributesByTag[attribute.TagID], attribute)
	}
	details := make([]TagDetails, 0, len(tags))
	for _, tag := range tags {
		details = append(details, TagDetails{Tag: tag, Attributes: attributesByTag[tag.ID]})
	}
	return details, nil
}

func (store *Store) GetTag(context context.Context, id int64) (*TagDetails, error) {
	tag, err := store.queries.GetTagByID(context, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	attributes, err := store.queries.ListTagAttributesByTagID(context, id)
	if err != nil {
		return nil, err
	}
	return &TagDetails{Tag: tag, Attributes: attributes}, nil
}

func (store *Store) SaveTag(context context.Context, id int64, name string, attributes []Attribute) (*TagDetails, error) {
	if len(attributes) == 0 {
		return nil, ErrAttributesRequired
	}
	seenCodes := make(map[dbgen.TagAttributeCode]bool)
	for _, attribute := range attributes {
		if !validAttribute(attribute) || seenCodes[attribute.Code] {
			return nil, ErrInvalidAttribute
		}
		seenCodes[attribute.Code] = true
	}

	transaction, err := store.pool.Begin(context)
	if err != nil {
		return nil, err
	}
	defer transaction.Rollback(context)
	queries := store.queries.WithTx(transaction)

	var tag dbgen.Tag
	if id == 0 {
		tag, err = queries.CreateTag(context, strings.TrimSpace(name))
	} else {
		tag, err = queries.UpdateTag(context, dbgen.UpdateTagParams{ID: id, Name: strings.TrimSpace(name)})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, mapNameError(err)
	}
	if err := queries.DeleteTagAttributes(context, tag.ID); err != nil {
		return nil, err
	}
	for _, attribute := range attributes {
		if err := queries.CreateTagAttribute(context, dbgen.CreateTagAttributeParams{
			TagID:     tag.ID,
			Attribute: attribute.Code,
			Value:     strings.TrimSpace(attribute.Value),
		}); err != nil {
			return nil, err
		}
	}
	if err := queries.RebuildTaskTags(context); err != nil {
		return nil, err
	}
	if err := queries.RebuildTaskQueues(context); err != nil {
		return nil, err
	}
	if err := transaction.Commit(context); err != nil {
		return nil, err
	}
	return store.GetTag(context, tag.ID)
}

func (store *Store) DeleteTag(context context.Context, id int64) error {
	transaction, err := store.pool.Begin(context)
	if err != nil {
		return err
	}
	defer transaction.Rollback(context)
	queries := store.queries.WithTx(transaction)
	rowsAffected, err := queries.DeleteTag(context, id)
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrNotFound
	}
	if err := queries.RebuildTaskTags(context); err != nil {
		return err
	}
	if err := queries.RebuildTaskQueues(context); err != nil {
		return err
	}
	return transaction.Commit(context)
}

func (store *Store) ListQueues(context context.Context) ([]QueueDetails, error) {
	queues, err := store.queries.ListQueues(context)
	if err != nil {
		return nil, err
	}
	tags, err := store.queries.ListTags(context)
	if err != nil {
		return nil, err
	}
	agents, err := store.queries.ListAgents(context)
	if err != nil {
		return nil, err
	}
	tagRelations, err := store.queries.ListQueueTagRelations(context)
	if err != nil {
		return nil, err
	}
	agentRelations, err := store.queries.ListQueueAgentRelations(context)
	if err != nil {
		return nil, err
	}

	tagsByID := make(map[int64]dbgen.Tag, len(tags))
	for _, tag := range tags {
		tagsByID[tag.ID] = tag
	}
	agentsByID := make(map[int64]dbgen.Agent, len(agents))
	for _, agent := range agents {
		agentsByID[agent.ID] = agent
	}
	tagsByQueue := make(map[int64][]dbgen.Tag)
	for _, relation := range tagRelations {
		if tag, ok := tagsByID[relation.TagID]; ok {
			tagsByQueue[relation.QueueID] = append(tagsByQueue[relation.QueueID], tag)
		}
	}
	agentsByQueue := make(map[int64][]dbgen.Agent)
	for _, relation := range agentRelations {
		if agent, ok := agentsByID[relation.AgentID]; ok {
			agentsByQueue[relation.QueueID] = append(agentsByQueue[relation.QueueID], agent)
		}
	}

	details := make([]QueueDetails, 0, len(queues))
	for _, queue := range queues {
		details = append(details, QueueDetails{
			Queue:  queue,
			Tags:   tagsByQueue[queue.ID],
			Agents: agentsByQueue[queue.ID],
		})
	}
	return details, nil
}

func (store *Store) GetQueue(context context.Context, id int64) (*QueueDetails, error) {
	queue, err := store.queries.GetQueueByID(context, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	tagIDs, err := store.queries.ListQueueTagIDs(context, id)
	if err != nil {
		return nil, err
	}
	agentIDs, err := store.queries.ListQueueAgentIDs(context, id)
	if err != nil {
		return nil, err
	}
	details := &QueueDetails{Queue: queue}
	for _, tagID := range tagIDs {
		tag, err := store.queries.GetTagByID(context, tagID)
		if err != nil {
			return nil, err
		}
		details.Tags = append(details.Tags, tag)
	}
	for _, agentID := range agentIDs {
		agent, err := store.queries.GetAgentByID(context, agentID)
		if err != nil {
			return nil, err
		}
		details.Agents = append(details.Agents, agent)
	}
	return details, nil
}

func (store *Store) SaveQueue(context context.Context, id int64, name string, tagIDs, agentIDs []int64) (*QueueDetails, error) {
	transaction, err := store.pool.Begin(context)
	if err != nil {
		return nil, err
	}
	defer transaction.Rollback(context)
	queries := store.queries.WithTx(transaction)

	var queue dbgen.Queue
	if id == 0 {
		queue, err = queries.CreateQueue(context, strings.TrimSpace(name))
	} else {
		queue, err = queries.UpdateQueue(context, dbgen.UpdateQueueParams{ID: id, Name: strings.TrimSpace(name)})
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, mapNameError(err)
	}
	if err := queries.DeleteQueueTags(context, queue.ID); err != nil {
		return nil, err
	}
	if err := queries.DeleteQueueAgents(context, queue.ID); err != nil {
		return nil, err
	}
	for _, tagID := range uniqueIDs(tagIDs) {
		if err := queries.AddTagToQueue(context, dbgen.AddTagToQueueParams{QueueID: queue.ID, TagID: tagID}); err != nil {
			return nil, err
		}
	}
	for _, agentID := range uniqueIDs(agentIDs) {
		if err := queries.AssignAgentToQueue(context, dbgen.AssignAgentToQueueParams{QueueID: queue.ID, AgentID: agentID}); err != nil {
			return nil, err
		}
	}
	if err := queries.RebuildTaskQueues(context); err != nil {
		return nil, err
	}
	if err := transaction.Commit(context); err != nil {
		return nil, err
	}
	return store.GetQueue(context, queue.ID)
}

func (store *Store) DeleteQueue(context context.Context, id int64) error {
	transaction, err := store.pool.Begin(context)
	if err != nil {
		return err
	}
	defer transaction.Rollback(context)
	rowsAffected, err := store.queries.WithTx(transaction).DeleteQueue(context, id)
	if err != nil {
		return err
	}
	if rowsAffected == 0 {
		return ErrNotFound
	}
	return transaction.Commit(context)
}

func validAttribute(attribute Attribute) bool {
	if strings.TrimSpace(attribute.Value) == "" {
		return false
	}
	switch attribute.Code {
	case dbgen.TagAttributeCodeTitle, dbgen.TagAttributeCodeDescription:
		return true
	case dbgen.TagAttributeCodePriority:
		return attribute.Value == string(dbgen.TaskPriorityLow) ||
			attribute.Value == string(dbgen.TaskPriorityMedium) ||
			attribute.Value == string(dbgen.TaskPriorityHigh)
	default:
		return false
	}
}

func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]bool)
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}
	return result
}

func mapNameError(err error) error {
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) && pgError.Code == "23505" {
		return ErrNameTaken
	}
	return err
}
