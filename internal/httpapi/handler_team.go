package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/hackfeed/taskmaster/internal/service"
)

// createTeam godoc
//
//	@Summary		Create a team
//	@Description	The caller becomes the team owner. The team row and the owner membership are written in one transaction.
//	@Tags			teams
//	@Accept			json
//	@Produce		json
//	@Param			request	body		CreateTeamRequest	true	"Team name"
//	@Success		201		{object}	domain.Team
//	@Failure		400		{object}	ErrorBody
//	@Failure		401		{object}	ErrorBody
//	@Security		BearerAuth
//	@Router			/api/v1/teams [post]
func (h *handlers) createTeam(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		abortWithError(c, err)
		return
	}
	var req CreateTeamRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}

	team, err := h.teams.Create(c.Request.Context(), id, req.Name)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, team)
}

// listTeams godoc
//
//	@Summary		List the teams of the current user
//	@Description	Only teams the caller belongs to, with their role in each of them.
//	@Tags			teams
//	@Produce		json
//	@Success		200	{object}	TeamsResponse
//	@Failure		401	{object}	ErrorBody
//	@Security		BearerAuth
//	@Router			/api/v1/teams [get]
func (h *handlers) listTeams(c *gin.Context) {
	id, err := userID(c)
	if err != nil {
		abortWithError(c, err)
		return
	}

	teams, err := h.teams.List(c.Request.Context(), id)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, TeamsResponse{Items: teams})
}

// getTeam godoc
//
//	@Summary	Get one team
//	@Tags		teams
//	@Produce	json
//	@Param		id	path		int	true	"Team id"
//	@Success	200	{object}	domain.Team
//	@Failure	401	{object}	ErrorBody
//	@Failure	404	{object}	ErrorBody	"Unknown team, or the caller is not a member"
//	@Security	BearerAuth
//	@Router		/api/v1/teams/{id} [get]
func (h *handlers) getTeam(c *gin.Context) {
	id, teamID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}

	team, err := h.teams.Get(c.Request.Context(), id, teamID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, team)
}

// listTeamMembers godoc
//
//	@Summary	List team members
//	@Tags		teams
//	@Produce	json
//	@Param		id	path		int	true	"Team id"
//	@Success	200	{object}	MembersResponse
//	@Failure	401	{object}	ErrorBody
//	@Failure	404	{object}	ErrorBody
//	@Security	BearerAuth
//	@Router		/api/v1/teams/{id}/members [get]
func (h *handlers) listTeamMembers(c *gin.Context) {
	id, teamID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}

	members, err := h.teams.Members(c.Request.Context(), id, teamID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, MembersResponse{Items: members})
}

// inviteMember godoc
//
//	@Summary		Add a user to the team
//	@Description	Owner and admin only. The invitee is identified by `user_id` or `email`. The owner role is never granted this way.
//	@Tags			teams
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int				true	"Team id"
//	@Param			request	body		InviteRequest	true	"Invitee and role"
//	@Success		201		{object}	domain.TeamMember
//	@Failure		400		{object}	ErrorBody	"Unknown user, or a role that cannot be granted"
//	@Failure		401		{object}	ErrorBody
//	@Failure		403		{object}	ErrorBody	"The caller is a plain member"
//	@Failure		404		{object}	ErrorBody
//	@Failure		409		{object}	ErrorBody	"The user is already a member"
//	@Security		BearerAuth
//	@Router			/api/v1/teams/{id}/invite [post]
func (h *handlers) inviteMember(c *gin.Context) {
	id, teamID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}
	var req InviteRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}

	member, err := h.teams.Invite(c.Request.Context(), id, teamID, service.InviteInput{
		UserID: req.UserID,
		Email:  req.Email,
		Role:   req.Role,
	})
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusCreated, member)
}

// changeMemberRole godoc
//
//	@Summary		Change a member's role
//	@Description	Owner only. The owner's own role is immutable, so a team always keeps its creator.
//	@Tags			teams
//	@Accept			json
//	@Produce		json
//	@Param			id		path		int					true	"Team id"
//	@Param			user_id	path		int					true	"Member user id"
//	@Param			request	body		ChangeRoleRequest	true	"New role"
//	@Success		200		{object}	domain.TeamMember
//	@Failure		400		{object}	ErrorBody
//	@Failure		401		{object}	ErrorBody
//	@Failure		403		{object}	ErrorBody	"The caller is not the owner, or the target is the owner"
//	@Failure		404		{object}	ErrorBody
//	@Security		BearerAuth
//	@Router			/api/v1/teams/{id}/members/{user_id} [put]
func (h *handlers) changeMemberRole(c *gin.Context) {
	id, teamID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}
	targetID, err := pathID(c, "user_id")
	if err != nil {
		abortWithError(c, err)
		return
	}
	var req ChangeRoleRequest
	if err := bindJSON(c, &req); err != nil {
		abortWithError(c, err)
		return
	}

	member, err := h.teams.ChangeRole(c.Request.Context(), id, teamID, targetID, req.Role)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, member)
}

// teamStats godoc
//
//	@Summary		Team analytics report
//	@Description	Owner and admin only. Produced by a single SQL statement (CTEs, joins, aggregates, date arithmetic) scoped to one team: tasks per status, top-3 assignees by tasks closed in the last 30 days, average closing time and comment counts per task.
//	@Tags			teams
//	@Produce		json
//	@Param			id	path		int	true	"Team id"
//	@Success		200	{object}	domain.TeamStats
//	@Failure		401	{object}	ErrorBody
//	@Failure		403	{object}	ErrorBody	"The caller is a plain member"
//	@Failure		404	{object}	ErrorBody	"Unknown team, or the caller is not a member"
//	@Security		BearerAuth
//	@Router			/api/v1/teams/{id}/stats [get]
func (h *handlers) teamStats(c *gin.Context) {
	id, teamID, err := userAndPathID(c, "id")
	if err != nil {
		abortWithError(c, err)
		return
	}

	stats, err := h.stats.Team(c.Request.Context(), id, teamID)
	if err != nil {
		abortWithError(c, err)
		return
	}
	c.JSON(http.StatusOK, stats)
}
