package model

import (
	"time"

	"gorm.io/gorm"
)

// timePtr converts GORM's soft-delete marker to the domain's nullable time.
//
// gorm.DeletedAt is a sql.NullTime under the hood, so an unset value carries a
// zero Time with Valid=false. Reading .Time without checking .Valid would give
// the domain a non-nil pointer to year 1, and IsDeleted() would report true for
// every live row.
func timePtr(d gorm.DeletedAt) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}

// deletedAt converts the domain's nullable time to GORM's marker.
func deletedAt(t *time.Time) gorm.DeletedAt {
	if t == nil {
		return gorm.DeletedAt{}
	}
	return gorm.DeletedAt{Time: *t, Valid: true}
}
