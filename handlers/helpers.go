package handlers

import (
	"errors"
	"net/http"

	"billing-api/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RespondError sends a JSON error response with the given status code and message.
func RespondError(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message})
}

// BindJSON binds the request body to the given struct. Returns true on success.
// On failure it responds with a 400 error and returns false.
func BindJSON(c *gin.Context, obj interface{}) bool {
	if err := c.ShouldBindJSON(obj); err != nil {
		RespondError(c, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

// RequireExists looks up a record by primary key. Returns true if found.
// On not-found it responds with 404 using notFoundMsg; on other DB errors it
// responds with 500. Returns false in both error cases.
func RequireExists(c *gin.Context, dest interface{}, id string, notFoundMsg string) bool {
	if err := db.DB.First(dest, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			RespondError(c, http.StatusNotFound, notFoundMsg)
		} else {
			RespondError(c, http.StatusInternalServerError, "Database error")
		}
		return false
	}
	return true
}
