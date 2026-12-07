package service

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/jniltinho/reqfire/internal/apiclient"
	"github.com/jniltinho/reqfire/internal/model"
)

// slotMeta is what the plain columns say about a sealed part: where it may be sent.
type slotMeta struct {
	Hosts []string `json:"hosts"`
}

// itemData is the JSON of an item's non-secret parts.
type itemData struct {
	Request *apiclient.Draft `json:"request,omitempty"` // rest and graphql items
	Auth    apiclient.Auth   `json:"auth"`              // collections and folders
	Headers []apiclient.KV   `json:"headers,omitempty"` // collections and folders
}

// ItemView is an item as the API returns it: sealed values only as "stored" marks with their hosts.
type ItemView struct {
	model.ClientItem
	Request  *apiclient.Draft    `json:"request,omitempty"`
	Auth     *apiclient.Auth     `json:"auth,omitempty"`
	Headers  []apiclient.KV      `json:"headers,omitempty"`
	Secrets  map[string][]string `json:"secrets"`  // slot → allowed hosts
	Requests int                 `json:"requests"` // requests inside (collections and folders)
}

// ItemInput creates or changes an item.
type ItemInput struct {
	Kind        string              `json:"kind"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	ParentID    *uint               `json:"parent_id"`
	Request     *apiclient.Draft    `json:"request"`
	Auth        *apiclient.Auth     `json:"auth"`
	Headers     []apiclient.KV      `json:"headers"`
	Hosts       map[string][]string `json:"hosts"`      // allowed hosts of sealed parts (slot → hosts)
	UpdatedAt   *time.Time          `json:"updated_at"` // the version the edit started from (409 when it changed)
}

func (s *Service) itemSecrets(it *model.ClientItem) (map[string]string, map[string]slotMeta) {
	sec := map[string]string{}
	if len(it.Secret) > 0 {
		if txt, err := s.Box.Open(it.Secret); err == nil {
			_ = json.Unmarshal([]byte(txt), &sec)
		}
	}
	meta := map[string]slotMeta{}
	_ = json.Unmarshal([]byte(it.Meta), &meta)
	return sec, meta
}

func readItemData(it *model.ClientItem) itemData {
	var d itemData
	_ = json.Unmarshal([]byte(it.Data), &d)
	return d
}

func (s *Service) itemView(it *model.ClientItem) ItemView {
	v := ItemView{ClientItem: *it, Secrets: map[string][]string{}}
	d := readItemData(it)
	if it.Kind == model.ItemREST || it.Kind == model.ItemGraphQL {
		v.Request = d.Request
	} else {
		a := d.Auth
		v.Auth, v.Headers = &a, d.Headers
	}
	_, meta := s.itemSecrets(it)
	for slot, m := range meta {
		v.Secrets[slot] = m.Hosts
	}
	return v
}

// Collections lists the collections with the number of requests each holds.
func (s *Service) Collections() []ItemView {
	var cs []model.ClientItem
	s.DB.Where("kind = ?", model.ItemCollection).Order("position, name").Find(&cs)
	type cnt struct {
		CollectionID uint
		N            int
	}
	var counts []cnt
	s.DB.Model(&model.ClientItem{}).Select("collection_id, count(*) as n").Where("kind IN ?", []string{model.ItemREST, model.ItemGraphQL}).
		Group("collection_id").Scan(&counts)
	byID := map[uint]int{}
	for _, c := range counts {
		byID[c.CollectionID] = c.N
	}
	out := []ItemView{}
	for i := range cs {
		v := s.itemView(&cs[i])
		v.Requests = byID[cs[i].ID]
		out = append(out, v)
	}
	return out
}

// CollectionTree lists every item of a collection (the collection first), each with its parent, in order.
func (s *Service) CollectionTree(id uint) ([]ItemView, error) {
	var root model.ClientItem
	if err := s.DB.First(&root, "id = ? AND kind = ?", id, model.ItemCollection).Error; err != nil {
		return nil, NotFound("collection")
	}
	var items []model.ClientItem
	s.DB.Where("collection_id = ? AND id <> ?", id, id).Order("position, id").Find(&items)
	out := []ItemView{s.itemView(&root)}
	children := map[uint][]uint{}
	for _, it := range items {
		if it.ParentID != nil {
			children[*it.ParentID] = append(children[*it.ParentID], it.ID)
		}
	}
	byID := map[uint]*model.ClientItem{}
	for i := range items {
		byID[items[i].ID] = &items[i]
	}
	var count func(uint) int
	count = func(id uint) int {
		n := 0
		for _, c := range children[id] {
			if k := byID[c].Kind; k == model.ItemREST || k == model.ItemGraphQL {
				n++
			} else {
				n += count(c)
			}
		}
		return n
	}
	out[0].Requests = count(root.ID)
	for i := range items {
		v := s.itemView(&items[i])
		if items[i].Kind == model.ItemFolder {
			v.Requests = count(items[i].ID)
		}
		out = append(out, v)
	}
	return out, nil
}

// ClientItem returns one item.
func (s *Service) ClientItem(id uint) (ItemView, error) {
	var it model.ClientItem
	if err := s.DB.First(&it, id).Error; err != nil {
		return ItemView{}, NotFound("item")
	}
	return s.itemView(&it), nil
}

// literalHost is the host of a URL typed without variables in its host, or "".
func literalHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.HasPrefix(raw, "{{") {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || strings.Contains(u.Host, "{{") {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// sealer moves typed secret values into sealed slots, keeping a stored value the edit did not retype.
type sealer struct {
	old      map[string]string
	oldMeta  map[string]slotMeta
	sec      map[string]string
	meta     map[string]slotMeta
	hosts    map[string][]string
	defHost  string
	problems map[string]string
}

// take decides what a typed secret field becomes: a value referencing a variable stays plain (the variable holds
// the secret), anything else typed is sealed, an empty value of a stored field keeps the sealed one.
func (z *sealer) take(slot string, value *string, stored *bool, field string) {
	v := *value
	switch {
	case v == "" && *stored:
		if old, ok := z.old[slot]; ok {
			z.sec[slot] = old
			z.meta[slot] = z.hostsFor(slot, field)
			return
		}
		z.problems[field] = "the stored value is missing: type it again"
		*stored = false
	case v == "":
		*stored = false
	case strings.Contains(v, "{{"):
		*stored = false
	default:
		z.sec[slot] = v
		z.meta[slot] = z.hostsFor(slot, field)
		*value, *stored = "", true
	}
}

func (z *sealer) hostsFor(slot, field string) slotMeta {
	if h, ok := z.hosts[slot]; ok {
		var clean []string
		for _, x := range h {
			if x = strings.ToLower(strings.TrimSpace(x)); x != "" {
				clean = append(clean, x)
			}
		}
		if len(clean) > 0 {
			return slotMeta{Hosts: clean}
		}
	}
	if m, ok := z.oldMeta[slot]; ok && len(m.Hosts) > 0 {
		return m
	}
	if z.defHost != "" {
		return slotMeta{Hosts: []string{z.defHost}}
	}
	z.problems[field] = "name the hosts this secret may be sent to"
	return slotMeta{}
}

func (z *sealer) auth(a *apiclient.Auth) {
	switch a.Type {
	case apiclient.AuthBearer:
		z.take(apiclient.SlotToken, &a.Token, &a.Stored, "auth.token")
		a.Password, a.Value = "", ""
	case apiclient.AuthBasic:
		z.take(apiclient.SlotPassword, &a.Password, &a.Stored, "auth.password")
		a.Token, a.Value = "", ""
	case apiclient.AuthAPIKey:
		z.take(apiclient.SlotAPIKey, &a.Value, &a.Stored, "auth.value")
		a.Token, a.Password = "", ""
	default:
		a.Token, a.Password, a.Value, a.Stored = "", "", "", false
	}
}

func (z *sealer) headers(rows []apiclient.KV) {
	for i := range rows {
		h := &rows[i]
		if !h.Secret && !h.Stored {
			continue
		}
		h.Secret = true
		z.take(apiclient.HeaderSlot(h.Name), &h.Value, &h.Stored, "headers."+h.Name)
	}
}

// SaveClientItem creates (id 0) or updates an item.
func (s *Service) SaveClientItem(p *Principal, id uint, in ItemInput) (ItemView, error) {
	f := map[string]string{}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 120 {
		f["name"] = "1 to 120 characters"
	}
	var it model.ClientItem
	if id != 0 {
		if err := s.DB.First(&it, id).Error; err != nil {
			return ItemView{}, NotFound("item")
		}
		if in.UpdatedAt != nil && in.UpdatedAt.UnixMilli() != it.UpdatedAt.UnixMilli() {
			return ItemView{}, Conflict("this item was changed by " + it.UpdatedBy + " since you opened it: reload it")
		}
		in.Kind = it.Kind
	} else {
		switch in.Kind {
		case model.ItemCollection, model.ItemFolder, model.ItemREST, model.ItemGraphQL:
		default:
			f["kind"] = "collection, folder, rest or graphql"
		}
		if in.Kind == model.ItemCollection {
			in.ParentID = nil
		} else {
			if in.ParentID == nil {
				f["parent_id"] = "choose a collection or a folder"
			} else {
				var parent model.ClientItem
				if s.DB.First(&parent, *in.ParentID).Error != nil || (parent.Kind != model.ItemCollection && parent.Kind != model.ItemFolder) {
					f["parent_id"] = "not a collection or a folder"
				} else {
					it.CollectionID = parent.CollectionID
					it.ParentID = in.ParentID
				}
			}
		}
		it.Kind = in.Kind
	}
	old, oldMeta := s.itemSecrets(&it)
	z := &sealer{old: old, oldMeta: oldMeta, sec: map[string]string{}, meta: map[string]slotMeta{}, hosts: in.Hosts, problems: f}
	var d itemData
	if in.Kind == model.ItemREST || in.Kind == model.ItemGraphQL {
		if in.Request == nil {
			f["request"] = "missing"
		} else {
			r := *in.Request
			r.Kind = in.Kind
			if strings.TrimSpace(r.URL) == "" {
				f["request.url"] = "required"
			}
			z.defHost = literalHost(r.URL)
			z.auth(&r.Auth)
			z.headers(r.Headers)
			for i := range r.Body.Fields {
				r.Body.Fields[i].Data = "" // file contents are never stored
			}
			for _, c := range r.Captures {
				if err := apiclient.ValidVarName(c.Var); err != nil {
					f["request.captures"] = err.Error()
				}
			}
			d.Request = &r
		}
	} else {
		if in.Auth != nil {
			d.Auth = *in.Auth
		}
		if d.Auth.Type == "" {
			d.Auth.Type = apiclient.AuthInherit
			if in.Kind == model.ItemCollection {
				d.Auth.Type = apiclient.AuthNone
			}
		}
		d.Headers = in.Headers
		z.auth(&d.Auth)
		z.headers(d.Headers)
	}
	if len(f) > 0 {
		return ItemView{}, Invalid(f)
	}
	db, _ := json.Marshal(d)
	mb, _ := json.Marshal(z.meta)
	secJSON, _ := json.Marshal(z.sec)
	it.Name, it.Description, it.Data, it.Meta, it.UpdatedBy = in.Name, strings.TrimSpace(in.Description), string(db), string(mb), p.Username
	it.Secret = nil
	if len(z.sec) > 0 {
		it.Secret = s.Box.Seal(string(secJSON))
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		if id == 0 {
			var max struct{ M int }
			q := tx.Model(&model.ClientItem{}).Select("coalesce(max(position), -1) as m")
			if it.ParentID == nil {
				q = q.Where("parent_id IS NULL")
			} else {
				q = q.Where("parent_id = ?", *it.ParentID)
			}
			q.Scan(&max)
			it.Position = max.M + 1
			if err := tx.Create(&it).Error; err != nil {
				return err
			}
			if it.Kind == model.ItemCollection {
				it.CollectionID = it.ID
				return tx.Model(&it).Update("collection_id", it.ID).Error
			}
			return nil
		}
		return tx.Save(&it).Error
	})
	if err != nil {
		return ItemView{}, err
	}
	return s.itemView(&it), nil
}

// descendants are the ids under an item (not the item).
func (s *Service) descendants(tx *gorm.DB, id uint) []uint {
	var out []uint
	queue := []uint{id}
	for len(queue) > 0 {
		var ids []uint
		tx.Model(&model.ClientItem{}).Where("parent_id IN ?", queue).Pluck("id", &ids)
		out = append(out, ids...)
		queue = ids
	}
	return out
}

// DeleteClientItem deletes an item and everything under it; it returns how many requests went with it.
func (s *Service) DeleteClientItem(id uint) (model.ClientItem, int, error) {
	var it model.ClientItem
	if err := s.DB.First(&it, id).Error; err != nil {
		return it, 0, NotFound("item")
	}
	var n int64
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		ids := append(s.descendants(tx, id), id)
		tx.Model(&model.ClientItem{}).Where("id IN ? AND kind IN ?", ids, []string{model.ItemREST, model.ItemGraphQL}).Count(&n)
		return tx.Delete(&model.ClientItem{}, ids).Error
	})
	return it, int(n), err
}

// MoveInput places an item under another parent (or reorders it) at a position among its new siblings.
type MoveInput struct {
	ParentID *uint `json:"parent_id"`
	Position int   `json:"position"`
}

// MoveClientItem moves an item, also into another collection, keeping the order of the siblings.
func (s *Service) MoveClientItem(p *Principal, id uint, in MoveInput) (ItemView, error) {
	var it model.ClientItem
	if err := s.DB.First(&it, id).Error; err != nil {
		return ItemView{}, NotFound("item")
	}
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		newColl := it.CollectionID
		if it.Kind == model.ItemCollection {
			in.ParentID = nil
		} else {
			if in.ParentID == nil {
				return Invalid(map[string]string{"parent_id": "choose a collection or a folder"})
			}
			var parent model.ClientItem
			if tx.First(&parent, *in.ParentID).Error != nil || (parent.Kind != model.ItemCollection && parent.Kind != model.ItemFolder) {
				return Invalid(map[string]string{"parent_id": "not a collection or a folder"})
			}
			sub := s.descendants(tx, id)
			for _, d := range append(sub, id) {
				if d == parent.ID {
					return Invalid(map[string]string{"parent_id": "an item cannot go inside itself"})
				}
			}
			newColl = parent.CollectionID
			if newColl != it.CollectionID && len(sub) > 0 {
				if err := tx.Model(&model.ClientItem{}).Where("id IN ?", sub).Update("collection_id", newColl).Error; err != nil {
					return err
				}
			}
		}
		var sibs []model.ClientItem
		q := tx.Where("id <> ?", id).Order("position, id")
		if in.ParentID == nil {
			q = q.Where("parent_id IS NULL")
		} else {
			q = q.Where("parent_id = ?", *in.ParentID)
		}
		q.Find(&sibs)
		pos := in.Position
		if pos < 0 || pos > len(sibs) {
			pos = len(sibs)
		}
		order := append(append(append([]model.ClientItem{}, sibs[:pos]...), it), sibs[pos:]...)
		for i, o := range order {
			if o.ID == id {
				continue
			}
			if o.Position != i {
				if err := tx.Model(&model.ClientItem{}).Where("id = ?", o.ID).Update("position", i).Error; err != nil {
					return err
				}
			}
		}
		it.ParentID, it.CollectionID, it.Position, it.UpdatedBy = in.ParentID, newColl, pos, p.Username
		return tx.Save(&it).Error
	})
	if err != nil {
		return ItemView{}, err
	}
	return s.itemView(&it), nil
}

// DuplicateClientItem copies an item (and what is under it) next to it, named "… (copy)".
func (s *Service) DuplicateClientItem(p *Principal, id uint) (ItemView, error) {
	var it model.ClientItem
	if err := s.DB.First(&it, id).Error; err != nil {
		return ItemView{}, NotFound("item")
	}
	var top model.ClientItem
	err := s.DB.Transaction(func(tx *gorm.DB) error {
		var copyOf func(src model.ClientItem, parent *uint, coll uint, name string, pos int) (model.ClientItem, error)
		copyOf = func(src model.ClientItem, parent *uint, coll uint, name string, pos int) (model.ClientItem, error) {
			c := src
			c.ID, c.ParentID, c.CollectionID, c.Name, c.Position, c.UpdatedBy = 0, parent, coll, name, pos, p.Username
			c.CreatedAt, c.UpdatedAt = time.Time{}, time.Time{}
			if err := tx.Create(&c).Error; err != nil {
				return c, err
			}
			if c.Kind == model.ItemCollection {
				c.CollectionID = c.ID
				tx.Model(&c).Update("collection_id", c.ID)
			}
			var kids []model.ClientItem
			tx.Where("parent_id = ?", src.ID).Order("position, id").Find(&kids)
			for _, k := range kids {
				if _, err := copyOf(k, &c.ID, c.CollectionID, k.Name, k.Position); err != nil {
					return c, err
				}
			}
			return c, nil
		}
		var max struct{ M int }
		q := tx.Model(&model.ClientItem{}).Select("coalesce(max(position), -1) as m")
		if it.ParentID == nil {
			q = q.Where("parent_id IS NULL")
		} else {
			q = q.Where("parent_id = ?", *it.ParentID)
		}
		q.Scan(&max)
		var err error
		top, err = copyOf(it, it.ParentID, it.CollectionID, fmt.Sprintf("%s (copy)", it.Name), max.M+1)
		return err
	})
	if err != nil {
		return ItemView{}, err
	}
	return s.itemView(&top), nil
}

// itemChain returns an item's folders (nearest first) and its collection as inheritance levels, secrets opened.
func (s *Service) itemChain(parentID *uint) []apiclient.Level {
	var out []apiclient.Level
	seen := map[uint]bool{}
	for parentID != nil && !seen[*parentID] {
		seen[*parentID] = true
		var it model.ClientItem
		if s.DB.First(&it, *parentID).Error != nil {
			break
		}
		d := readItemData(&it)
		out = append(out, apiclient.Level{Name: it.Name, Auth: d.Auth, Headers: d.Headers, Secrets: s.openSlots(&it, it.Kind+" "+it.Name)})
		parentID = it.ParentID
	}
	return out
}

// openSlots opens an item's sealed parts with their hosts.
func (s *Service) openSlots(it *model.ClientItem, owner string) map[string]apiclient.SecretValue {
	sec, meta := s.itemSecrets(it)
	out := map[string]apiclient.SecretValue{}
	for slot, v := range sec {
		out[slot] = apiclient.SecretValue{Value: v, Hosts: meta[slot].Hosts, Label: "the stored " + slotLabel(slot) + " of " + owner}
	}
	return out
}

func slotLabel(slot string) string {
	switch slot {
	case apiclient.SlotToken:
		return "bearer token"
	case apiclient.SlotPassword:
		return "password"
	case apiclient.SlotAPIKey:
		return "API key"
	}
	return "header " + strings.TrimPrefix(slot, "header.")
}
