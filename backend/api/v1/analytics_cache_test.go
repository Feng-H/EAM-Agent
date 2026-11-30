package v1

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ems/backend/internal/repository"
	"github.com/gin-gonic/gin"
)

func cacheKeyContext(url string) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", url, nil)
	return c
}

func TestAnalyticsCacheKeySeparatesScopes(t *testing.T) {
	admin := analyticsCacheKey("dashboard", nil, cacheKeyContext("/analytics/dashboard"))
	one := analyticsCacheKey("dashboard", repository.FactoryScope{1}, cacheKeyContext("/analytics/dashboard"))
	two := analyticsCacheKey("dashboard", repository.FactoryScope{2}, cacheKeyContext("/analytics/dashboard"))
	if admin == one || one == two {
		t.Fatalf("different factory scopes must not share a cache key: %q %q %q", admin, one, two)
	}

	// Order of granted factories must not create duplicate cache entries.
	a := analyticsCacheKey("dashboard", repository.FactoryScope{1, 2}, cacheKeyContext("/analytics/dashboard"))
	b := analyticsCacheKey("dashboard", repository.FactoryScope{2, 1}, cacheKeyContext("/analytics/dashboard"))
	if a != b {
		t.Fatalf("scope key must be order-independent: %q vs %q", a, b)
	}
}

func TestAnalyticsCacheKeyIncludesNonFactoryQueries(t *testing.T) {
	base := analyticsCacheKey("ranking", repository.FactoryScope{1}, cacheKeyContext("/analytics/rankings/mtbf"))
	otherLimit := analyticsCacheKey("ranking", repository.FactoryScope{1}, cacheKeyContext("/analytics/rankings/mtbf?limit=5"))
	if base == otherLimit {
		t.Fatal("different limits must not share a cache key")
	}

	// factory_ids is already represented by the resolved scope; including the
	// raw query would fragment the cache for no security benefit.
	withQuery := analyticsCacheKey("ranking", repository.FactoryScope{1}, cacheKeyContext("/analytics/rankings/mtbf?factory_ids=1"))
	if base != withQuery {
		t.Fatalf("factory query must not duplicate the scope key: %q vs %q", base, withQuery)
	}
}

func TestAnalyticsCacheKeyHasBucketAndPrefix(t *testing.T) {
	key := analyticsCacheKey("dashboard", repository.FactoryScope{1}, cacheKeyContext("/analytics/dashboard"))
	if !strings.HasPrefix(key, "ems:analytics:dashboard:1:") {
		t.Fatalf("unexpected key shape: %q", key)
	}
	if len(strings.Split(key, ":")) != 5 {
		t.Fatalf("key must end with a time bucket: %q", key)
	}
}
