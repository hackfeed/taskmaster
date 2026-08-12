package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hackfeed/taskmaster/internal/service"
)

// register godoc
//
//	@Summary		Register a user
//	@Description	Creates a user account. Emails are unique and case insensitive.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		RegisterRequest	true	"Credentials"
//	@Success		201		{object}	domain.User
//	@Failure		400		{object}	ErrorBody	"Invalid payload"
//	@Failure		409		{object}	ErrorBody	"Email is already registered"
//	@Failure		429		{object}	ErrorBody	"Rate limit exceeded"
//	@Router			/api/v1/register [post]
func (h *handlers) register(c *gin.Context) {
	var req RegisterRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}

	user, err := h.auth.Register(c.Request.Context(), service.RegisterInput{
		Email:    req.Email,
		Name:     req.Name,
		Password: req.Password,
	})
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, user)
}

// login godoc
//
//	@Summary		Exchange credentials for a JWT
//	@Description	Unknown email and wrong password answer alike, so the endpoint cannot be used to enumerate users.
//	@Tags			auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		LoginRequest	true	"Credentials"
//	@Success		200		{object}	LoginResponse
//	@Failure		400		{object}	ErrorBody	"Invalid payload"
//	@Failure		401		{object}	ErrorBody	"Invalid credentials"
//	@Failure		429		{object}	ErrorBody	"Rate limit exceeded"
//	@Router			/api/v1/login [post]
func (h *handlers) login(c *gin.Context) {
	var req LoginRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}

	session, err := h.auth.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, LoginResponse{
		Token:     session.Token,
		TokenType: "Bearer",
		ExpiresAt: session.ExpiresAt,
		User:      session.User,
	})
}

// currentUser godoc
//
//	@Summary	Current user
//	@Tags		auth
//	@Produce	json
//	@Success	200	{object}	domain.User
//	@Failure	401	{object}	ErrorBody	"Missing or invalid token"
//	@Security	BearerAuth
//	@Router		/api/v1/me [get]
func (h *handlers) currentUser(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		abortWithError(c, err)
		return
	}

	user, err := h.auth.UserByID(c.Request.Context(), id)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, user)
}
