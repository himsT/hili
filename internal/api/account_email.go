package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *Server) verifyEmail(c *gin.Context) {
	var body struct {
		Token string `json:"token"`
	}
	if !bind(c, &body) {
		return
	}
	if err := s.App.VerifyEmail(c.Request.Context(), body.Token, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"verified": true})
}

func (s *Server) forgotPassword(c *gin.Context) {
	var body struct {
		Email string `json:"email"`
	}
	if !bind(c, &body) {
		return
	}
	if err := s.App.ForgotPassword(c.Request.Context(), body.Email, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"sent": true})
}

func (s *Server) resetPassword(c *gin.Context) {
	var body struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !bind(c, &body) {
		return
	}
	if err := s.App.ResetPassword(c.Request.Context(), body.Token, body.Password, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"reset": true})
}

func (s *Server) resendVerification(c *gin.Context) {
	acc := currentAccount(c)
	if err := s.App.SendVerificationEmail(c.Request.Context(), acc.ID, c.ClientIP()); err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"sent": true})
}

func (s *Server) updateEmail(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !bind(c, &body) {
		return
	}
	acc := currentAccount(c)
	updated, err := s.App.UpdateEmail(c.Request.Context(), acc.ID, currentProfile(c),
		body.Email, body.Password, c.ClientIP())
	if err != nil {
		handleErr(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"account": updated})
}
