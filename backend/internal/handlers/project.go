package handlers

import (
	"net/http"
	"strings"

	"github.com/MRashedHossain/pocket/internal/models"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type contributionOut struct {
	ID     string `json:"id"`
	Member string `json:"member"`
	Amount int    `json:"amount"`
	Kind   string `json:"kind"`
	Txn    string `json:"txn"`
	Note   string `json:"note"`
	Date   string `json:"date"`
}

func toContribOut(c models.Contribution) contributionOut {
	kind := c.Kind
	if kind == "" {
		kind = models.ContributionDebit
	}
	return contributionOut{ID: c.ID, Member: c.Member, Amount: c.Amount, Kind: kind, Txn: c.Txn, Note: c.Note, Date: fmtDate(c.Date)}
}

// normalizeKind validates an incoming contribution kind. Empty defaults to
// debit; anything other than credit/debit is rejected.
func normalizeKind(k string) (string, bool) {
	switch k {
	case "":
		return models.ContributionDebit, true
	case models.ContributionCredit, models.ContributionDebit:
		return k, true
	default:
		return "", false
	}
}

type projectOut struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Target        int               `json:"target"`
	Note          string            `json:"note"`
	Members       []string          `json:"members"`
	Contributions []contributionOut `json:"contributions"`
}

func toProjectOut(p models.Project) projectOut {
	members := make([]string, len(p.Members))
	for i, m := range p.Members {
		members[i] = m.Name
	}
	contribs := make([]contributionOut, len(p.Contributions))
	for i, c := range p.Contributions {
		contribs[i] = toContribOut(c)
	}
	return projectOut{ID: p.ID, Name: p.Name, Target: p.Target, Note: p.Note, Members: members, Contributions: contribs}
}

func loadProject(db *gorm.DB, id, userID string) (*models.Project, error) {
	var p models.Project
	err := db.Preload("Members").Preload("Contributions").
		Where("id = ? AND user_id = ?", id, userID).First(&p).Error
	return &p, err
}

// projectListOut is a list item: totals instead of every contribution. The
// detail endpoint (GET /projects/:id) still returns the contributions.
type projectListOut struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Target            int      `json:"target"`
	Note              string   `json:"note"`
	Members           []string `json:"members"`
	TotalCredit       int      `json:"totalCredit"`
	TotalDebit        int      `json:"totalDebit"`
	Total             int      `json:"total"` // credit - debit
	ContributionCount int      `json:"contributionCount"`
}

// projectCursor: alphabetical, (LOWER(name), id).
var projectCursor = cursorSpec{n: 2}

func ListProjects(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		pg, ok := parsePage(c, projectCursor)
		if !ok {
			return
		}
		q := db.Preload("Members").Where("user_id = ?", currentUser(c).ID)
		if k := pg.after; k != nil {
			q = q.Where("(LOWER(name), id) > (?, ?)", k[0], k[1])
		}
		var projects []models.Project
		if dbErr(c, q.Order("LOWER(name), id").Limit(pg.limit+1).Find(&projects).Error) {
			return
		}
		projects = setNextCursor(c, pg, projects, func(p models.Project) []string { return []string{strings.ToLower(p.Name), p.ID} })

		// Contribution totals for the whole page in one grouped query.
		ids := make([]string, len(projects))
		for i, p := range projects {
			ids[i] = p.ID
		}
		var totals []struct {
			ProjectID string
			Credit    int64
			Debit     int64
			N         int
		}
		if len(ids) > 0 {
			err := db.Model(&models.Contribution{}).
				Select(`project_id,
					COALESCE(SUM(amount) FILTER (WHERE kind = ?), 0) AS credit,
					COALESCE(SUM(amount) FILTER (WHERE kind <> ? OR kind IS NULL OR kind = ''), 0) AS debit,
					COUNT(*) AS n`, models.ContributionCredit, models.ContributionCredit).
				Where("project_id IN ?", ids).Group("project_id").Scan(&totals).Error
			if dbErr(c, err) {
				return
			}
		}
		byID := make(map[string]int, len(totals))
		for i, t := range totals {
			byID[t.ProjectID] = i
		}

		out := make([]projectListOut, len(projects))
		for i, p := range projects {
			members := make([]string, len(p.Members))
			for j, m := range p.Members {
				members[j] = m.Name
			}
			o := projectListOut{ID: p.ID, Name: p.Name, Target: p.Target, Note: p.Note, Members: members}
			if j, ok := byID[p.ID]; ok {
				t := totals[j]
				o.TotalCredit, o.TotalDebit, o.ContributionCount = int(t.Credit), int(t.Debit), t.N
				o.Total = o.TotalCredit - o.TotalDebit
			}
			out[i] = o
		}
		c.JSON(http.StatusOK, out)
	}
}

func CreateProject(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var body struct {
			Name   string `json:"name" binding:"required"`
			Target int    `json:"target"`
			Note   string `json:"note"`
		}
		if !bindJSON(c, &body) {
			return
		}
		u := currentUser(c)
		p := models.Project{UserID: u.ID, Name: body.Name, Target: body.Target, Note: body.Note}
		if msg := validateProject(&p); msg != "" {
			validationErr(c, msg)
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&p).Error; err != nil {
				return err
			}
			return tx.Create(&models.ProjectMember{ProjectID: p.ID, Name: u.Name}).Error
		})
		if err != nil {
			errResp(c, http.StatusInternalServerError, "create_failed", "Could not create project")
			return
		}
		p2, err := loadProject(db, p.ID, u.ID)
		if dbErr(c, err) {
			return
		}
		c.JSON(http.StatusCreated, toProjectOut(*p2))
	}
}

func GetProject(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := loadProject(db, c.Param("id"), currentUser(c).ID)
		if err != nil {
			notFound(c, "Project")
			return
		}
		c.JSON(http.StatusOK, toProjectOut(*p))
	}
}

func ProjectSummary(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := loadProject(db, c.Param("id"), currentUser(c).ID)
		if err != nil {
			notFound(c, "Project")
			return
		}
		credit, debit := 0, 0
		for _, contrib := range p.Contributions {
			if contrib.Kind == models.ContributionDebit {
				debit += contrib.Amount
			} else {
				credit += contrib.Amount
			}
		}
		total := credit - debit
		remaining := 0
		pct := 0
		if p.Target > 0 {
			remaining = p.Target - total
			if remaining < 0 {
				remaining = 0
			}
			pctBase := total
			if pctBase < 0 {
				pctBase = 0
			}
			pct = pctBase * 100 / p.Target
			if pct > 100 {
				pct = 100
			}
		}
		c.JSON(http.StatusOK, gin.H{
			"target": p.Target, "totalContributed": total,
			"totalCredit": credit, "totalDebit": debit,
			"remaining": remaining, "pct": pct, "memberCount": len(p.Members),
		})
	}
}

func UpdateProject(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := loadProject(db, c.Param("id"), currentUser(c).ID)
		if err != nil {
			notFound(c, "Project")
			return
		}
		var body struct {
			Name   *string `json:"name"`
			Target *int    `json:"target"`
			Note   *string `json:"note"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if body.Name != nil {
			p.Name = *body.Name
		}
		if body.Target != nil {
			p.Target = *body.Target
		}
		if body.Note != nil {
			p.Note = *body.Note
		}
		if msg := validateProject(p); msg != "" {
			validationErr(c, msg)
			return
		}
		if dbErr(c, db.Omit("Members", "Contributions").Save(p).Error) {
			return
		}
		p2, err := loadProject(db, p.ID, currentUser(c).ID)
		if dbErr(c, err) {
			return
		}
		c.JSON(http.StatusOK, toProjectOut(*p2))
	}
}

func DeleteProject(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		err := db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Where("project_id = ?", p.ID).Delete(&models.Contribution{}).Error; err != nil {
				return err
			}
			if err := tx.Where("project_id = ?", p.ID).Delete(&models.ProjectMember{}).Error; err != nil {
				return err
			}
			return tx.Delete(&p).Error
		})
		if err != nil {
			errResp(c, http.StatusInternalServerError, "delete_failed", "Could not delete project")
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// ── Members ───────────────────────────────────────────────────────────────────

func ListMembers(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		members := []models.ProjectMember{}
		if dbErr(c, db.Where("project_id = ?", p.ID).Find(&members).Error) {
			return
		}
		c.JSON(http.StatusOK, members)
	}
}

func AddMember(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		var body struct {
			Name string `json:"name" binding:"required"`
		}
		if !bindJSON(c, &body) {
			return
		}
		name, msg := cleanName("name", body.Name, 60)
		if msg != "" {
			validationErr(c, msg)
			return
		}
		var existing models.ProjectMember
		if db.Where("project_id = ? AND name = ?", p.ID, name).First(&existing).Error == nil {
			c.JSON(http.StatusOK, existing)
			return
		}
		m := models.ProjectMember{ProjectID: p.ID, Name: name}
		if dbErr(c, db.Create(&m).Error) {
			return
		}
		c.JSON(http.StatusCreated, m)
	}
}

func GetMemberDetail(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		var m models.ProjectMember
		if db.Where("id = ? AND project_id = ?", c.Param("memberId"), p.ID).First(&m).Error != nil {
			notFound(c, "Member")
			return
		}
		var contribs []models.Contribution
		if dbErr(c, db.Where("project_id = ? AND member = ?", p.ID, m.Name).Find(&contribs).Error) {
			return
		}
		total := 0
		out := make([]contributionOut, len(contribs))
		for i, contrib := range contribs {
			if contrib.Kind == models.ContributionDebit {
				total -= contrib.Amount
			} else {
				total += contrib.Amount
			}
			out[i] = toContribOut(contrib)
		}
		c.JSON(http.StatusOK, gin.H{"name": m.Name, "totalContributed": total, "contributions": out})
	}
}

func RemoveMember(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		var m models.ProjectMember
		if db.Where("id = ? AND project_id = ?", c.Param("memberId"), p.ID).First(&m).Error != nil {
			notFound(c, "Member")
			return
		}
		var count int64
		if dbErr(c, db.Model(&models.Contribution{}).Where("project_id = ? AND member = ?", p.ID, m.Name).Count(&count).Error) {
			return
		}
		if count > 0 {
			errResp(c, http.StatusConflict, "conflict", "Cannot remove a member who has contributions")
			return
		}
		if dbErr(c, db.Delete(&m).Error) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}

// ── Contributions ─────────────────────────────────────────────────────────────

func ListContributions(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		var contribs []models.Contribution
		if dbErr(c, db.Where("project_id = ?", p.ID).Find(&contribs).Error) {
			return
		}
		out := make([]contributionOut, len(contribs))
		for i, contrib := range contribs {
			out[i] = toContribOut(contrib)
		}
		c.JSON(http.StatusOK, out)
	}
}

func AddContribution(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		var body struct {
			Member string `json:"member" binding:"required"`
			Amount int    `json:"amount" binding:"required"`
			Kind   string `json:"kind"`
			Txn    string `json:"txn" binding:"required"`
			Note   string `json:"note"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if body.Amount <= 0 {
			validationErr(c, "Amount must be greater than zero")
			return
		}
		kind, ok := normalizeKind(body.Kind)
		if !ok {
			validationErr(c, "Kind must be 'credit' or 'debit'")
			return
		}
		txn, msg := cleanName("txn", body.Txn, 60)
		if msg != "" {
			validationErr(c, msg)
			return
		}
		if !isMember(c, db, p.ID, body.Member) {
			return
		}
		contrib := models.Contribution{ProjectID: p.ID, Member: body.Member, Amount: body.Amount, Kind: kind, Txn: txn, Note: strings.TrimSpace(body.Note)}
		if dbErr(c, db.Create(&contrib).Error) {
			return
		}
		c.JSON(http.StatusCreated, toContribOut(contrib))
	}
}

func GetContribution(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		var contrib models.Contribution
		if db.Where("id = ? AND project_id = ?", c.Param("contributionId"), p.ID).First(&contrib).Error != nil {
			notFound(c, "Contribution")
			return
		}
		c.JSON(http.StatusOK, toContribOut(contrib))
	}
}

func UpdateContribution(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		var contrib models.Contribution
		if db.Where("id = ? AND project_id = ?", c.Param("contributionId"), p.ID).First(&contrib).Error != nil {
			notFound(c, "Contribution")
			return
		}
		var body struct {
			Member *string `json:"member"`
			Amount *int    `json:"amount"`
			Kind   *string `json:"kind"`
			Txn    *string `json:"txn"`
			Note   *string `json:"note"`
		}
		if !bindJSON(c, &body) {
			return
		}
		if body.Member != nil {
			if !isMember(c, db, p.ID, *body.Member) {
				return
			}
			contrib.Member = *body.Member
		}
		if body.Amount != nil {
			if *body.Amount <= 0 {
				validationErr(c, "Amount must be greater than zero")
				return
			}
			contrib.Amount = *body.Amount
		}
		if body.Kind != nil {
			kind, ok := normalizeKind(*body.Kind)
			if !ok {
				validationErr(c, "Kind must be 'credit' or 'debit'")
				return
			}
			contrib.Kind = kind
		}
		if body.Txn != nil {
			txn, msg := cleanName("txn", *body.Txn, 60)
			if msg != "" {
				validationErr(c, msg)
				return
			}
			contrib.Txn = txn
		}
		if body.Note != nil {
			contrib.Note = strings.TrimSpace(*body.Note)
		}
		if dbErr(c, db.Save(&contrib).Error) {
			return
		}
		c.JSON(http.StatusOK, toContribOut(contrib))
	}
}

func DeleteContribution(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		var p models.Project
		if db.Where("id = ? AND user_id = ?", c.Param("id"), currentUser(c).ID).First(&p).Error != nil {
			notFound(c, "Project")
			return
		}
		var contrib models.Contribution
		if db.Where("id = ? AND project_id = ?", c.Param("contributionId"), p.ID).First(&contrib).Error != nil {
			notFound(c, "Contribution")
			return
		}
		if dbErr(c, db.Delete(&contrib).Error) {
			return
		}
		c.Status(http.StatusNoContent)
	}
}

func validateProject(p *models.Project) string {
	name, msg := cleanName("name", p.Name, 80)
	if msg != "" {
		return msg
	}
	p.Name = name
	if p.Target < 0 {
		return "target cannot be negative"
	}
	p.Note = strings.TrimSpace(p.Note)
	return ""
}

// isMember checks that name is a member of the project, writing a 400 if not.
func isMember(c *gin.Context, db *gorm.DB, projectID, name string) bool {
	var n int64
	if dbErr(c, db.Model(&models.ProjectMember{}).Where("project_id = ? AND name = ?", projectID, name).Count(&n).Error) {
		return false
	}
	if n == 0 {
		validationErr(c, "member must be one of the project's members")
		return false
	}
	return true
}
