package v1

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ems/backend/internal/repository"
	"github.com/ems/backend/pkg/redis"
	"github.com/gin-gonic/gin"
)

// Analytics responses are read-heavy and expensive to assemble (the dashboard
// runs five queries plus authorization). A 30-second bucket keeps the numbers
// fresh enough for a management cockpit while collapsing a burst of identical
// requests into one database pass.
//
// The key includes the resolved factory scope and every non-factory query
// parameter, so different factory selections or limits can never share a
// result. Redis failures degrade to the uncached path; analytics stays available.
const (
	analyticsCacheBucket = 30 * time.Second
	analyticsCacheTTL    = 60 * time.Second
)

func analyticsCacheKey(name string, scope repository.FactoryScope, c *gin.Context) string {
	parts := []string{"ems:analytics", name}
	switch {
	case scope == nil:
		parts = append(parts, "all")
	case len(scope) == 0:
		parts = append(parts, "none")
	default:
		ids := make([]string, len(scope))
		for i, id := range scope {
			ids[i] = strconv.FormatUint(uint64(id), 10)
		}
		sort.Strings(ids)
		parts = append(parts, strings.Join(ids, ","))
	}

	q := c.Request.URL.Query()
	keys := make([]string, 0, len(q))
	for k := range q {
		if k == "factory_id" || k == "factory_ids" {
			continue // already represented by the scope
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, k+"="+strings.Join(q[k], ","))
	}
	parts = append(parts, strconv.FormatInt(time.Now().Unix()/int64(analyticsCacheBucket/time.Second), 10))
	return strings.Join(parts, ":")
}

// analyticsCached serves a successful GET from Redis when possible. Only 200
// responses are cached, so validation and permission errors are never reused.
func analyticsCached(c *gin.Context, name string, scope repository.FactoryScope, produce func() (int, interface{})) {
	key := analyticsCacheKey(name, scope, c)

	if redis.Client != nil {
		if raw, err := redis.Client.Get(redis.Ctx, key).Bytes(); err == nil {
			c.Header("X-Analytics-Cache", "HIT")
			c.Data(http.StatusOK, "application/json", raw)
			return
		}
	}

	status, payload := produce()
	if status != http.StatusOK || redis.Client == nil {
		c.JSON(status, payload)
		return
	}

	if raw, err := json.Marshal(payload); err == nil {
		_ = redis.Client.Set(redis.Ctx, key, raw, analyticsCacheTTL).Err()
	}
	c.Header("X-Analytics-Cache", "MISS")
	c.JSON(status, payload)
}
