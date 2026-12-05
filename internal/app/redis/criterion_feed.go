package redis

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/go-redis/redis/v8"
)

const criterionFeedTTL = time.Hour

type CriterionFeedEntry struct {
	CriterionID int `json:"criterion_id"`
	Position    int `json:"position"`
}

type CriterionFeedBatch struct {
	Number   int                  `json:"batch"`
	Criteria []CriterionFeedEntry `json:"criteria"`
}

func criterionFeedKey(sessionID string) string {
	return servicePrefix + "feed." + sessionID
}

func newCriterionFeedBatch(number int, criterionIDs []int) *CriterionFeedBatch {
	batch := &CriterionFeedBatch{
		Number:   number,
		Criteria: make([]CriterionFeedEntry, len(criterionIDs)),
	}
	for index, id := range criterionIDs {
		batch.Criteria[index] = CriterionFeedEntry{CriterionID: id, Position: index + 1}
	}
	return batch
}

func (c *Client) LoadCriterionFeed(ctx context.Context, sessionID string) (*CriterionFeedBatch, error) {
	value, err := c.client.Get(ctx, criterionFeedKey(sessionID)).Bytes()
	return decodeCriterionFeed(value, err)
}

func (c *Client) StartCriterionFeed(ctx context.Context, sessionID string, criterionIDs []int) (*CriterionFeedBatch, error) {
	batch := newCriterionFeedBatch(1, criterionIDs)
	value, err := json.Marshal(batch)
	if err != nil {
		return nil, err
	}
	if err := c.client.Set(ctx, criterionFeedKey(sessionID), value, criterionFeedTTL).Err(); err != nil {
		return nil, err
	}
	return batch, nil
}

// Сравнение номера и запись выполняются одной командой Redis.
// Повтор последнего запроса получает уже сформированную сотню.
var advanceCriterionFeed = redis.NewScript(`
	local current = redis.call("GET", KEYS[1])
	if not current then
		return false
	end
	if cjson.decode(current).batch ~= tonumber(ARGV[1]) then
		return current
	end
	redis.call("SET", KEYS[1], ARGV[2], "EX", ARGV[3])
	return ARGV[2]
`)

func (c *Client) AdvanceCriterionFeed(ctx context.Context, sessionID string, number int, criterionIDs []int) (*CriterionFeedBatch, error) {
	next := newCriterionFeedBatch(number+1, criterionIDs)
	value, err := json.Marshal(next)
	if err != nil {
		return nil, err
	}
	result, err := advanceCriterionFeed.Run(ctx, c.client, []string{criterionFeedKey(sessionID)},
		number, value, int(criterionFeedTTL/time.Second)).Text()
	return decodeCriterionFeed([]byte(result), err)
}

func decodeCriterionFeed(value []byte, err error) (*CriterionFeedBatch, error) {
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var batch CriterionFeedBatch
	if err := json.Unmarshal(value, &batch); err != nil {
		return nil, err
	}
	return &batch, nil
}
