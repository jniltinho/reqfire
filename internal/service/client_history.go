package service

import (
	"encoding/json"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

// HistoryEntry is one history row with the request as it was typed (sensitive values masked).
type HistoryEntry struct {
	model.ClientHistory
	Request *apiclient.Draft `json:"request,omitempty"`
}

// HistoryFilter selects a user's history.
type HistoryFilter struct {
	Text, Kind    string
	Limit, Offset int
}

// History lists the user's own entries, newest first, with the total.
func (s *Service) History(p *Principal, f HistoryFilter) ([]model.ClientHistory, int64) {
	q := s.DB.Model(&model.ClientHistory{}).Where("owner = ?", Owner(p))
	if f.Text != "" {
		q = q.Where("url LIKE ? OR method LIKE ?", "%"+f.Text+"%", f.Text+"%")
	}
	if f.Kind != "" {
		q = q.Where("kind = ?", f.Kind)
	}
	var total int64
	q.Count(&total)
	if f.Limit <= 0 || f.Limit > 500 {
		f.Limit = 100
	}
	out := []model.ClientHistory{}
	q.Order("created_at DESC, id DESC").Limit(f.Limit).Offset(f.Offset).Find(&out)
	return out, total
}

// HistoryItem returns one of the user's entries.
func (s *Service) HistoryItem(p *Principal, id uint) (HistoryEntry, error) {
	var h model.ClientHistory
	if err := s.DB.First(&h, "id = ? AND owner = ?", id, Owner(p)).Error; err != nil {
		return HistoryEntry{}, NotFound("history entry")
	}
	e := HistoryEntry{ClientHistory: h}
	if h.Data != "" {
		var d apiclient.Draft
		if json.Unmarshal([]byte(h.Data), &d) == nil {
			e.Request = &d
		}
	}
	return e, nil
}

// DeleteHistory deletes one of the user's entries (id 0: all of them) and returns how many went.
func (s *Service) DeleteHistory(p *Principal, id uint) int64 {
	q := s.DB.Where("owner = ?", Owner(p))
	if id != 0 {
		q = q.Where("id = ?", id)
	}
	return q.Delete(&model.ClientHistory{}).RowsAffected
}
