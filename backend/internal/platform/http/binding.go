package httpx

import "github.com/gin-gonic/gin"

// BindJSON binds and validates a request, passing failures to middleware.ErrorMiddleware.
func BindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		_ = c.Error(InvalidRequest(err))
		return false
	}

	return true
}

// BindQuery binds and validates query parameters, passing failures to error middleware.
func BindQuery(c *gin.Context, dst any) bool {
	if err := c.ShouldBindQuery(dst); err != nil {
		_ = c.Error(InvalidQuery(err))
		return false
	}
	return true
}
