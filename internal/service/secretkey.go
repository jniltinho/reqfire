package service

import (
	"fmt"

	"gorm.io/gorm"

	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/secret"
)

// OpenBox loads the secret key at path. A missing key is created only while no table holds a sealed value, and a
// key that does not open the stored secrets is refused, so a lost or wrong key never goes unnoticed.
func OpenBox(db *gorm.DB, path string) (*secret.Box, error) {
	var sample []byte
	var total int64
	for _, m := range model.Sealed() {
		var n int64
		db.Model(m).Where("length(secret) > 0").Count(&n)
		total += n
		if n > 0 && sample == nil {
			var row struct{ Secret []byte }
			db.Model(m).Select("secret").Where("length(secret) > 0").Limit(1).Scan(&row)
			sample = row.Secret
		}
	}
	box, err := secret.Load(path, total == 0)
	if err != nil {
		return nil, err
	}
	if sample != nil {
		if _, err := box.Open(sample); err != nil {
			return nil, fmt.Errorf("the secret key %s does not open the secrets in the database", path)
		}
	}
	return box, nil
}
