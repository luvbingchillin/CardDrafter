package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type SetAnalytics struct {
	ID               bson.ObjectID `bson:"_id,omitempty"        json:"id"`
	SetCode          string        `bson:"set_code"            json:"set_code"`
	TotalPacksOpened int64         `bson:"total_packs_opened"  json:"total_packs_opened"`
	MythicCount      int64         `bson:"mythic_count"        json:"mythic_count"`
	RareCount        int64         `bson:"rare_count"          json:"rare_count"`
	UncommonCount    int64         `bson:"uncommon_count"      json:"uncommon_count"`
	CommonCount      int64         `bson:"common_count"        json:"common_count"`
	LastUpdated      time.Time     `bson:"last_updated"        json:"last_updated"`
}

type LuckLeaderboardEntry struct {
	UserID      string    `bson:"user_id"      json:"user_id"`
	PacksOpened int64     `bson:"packs_opened" json:"packs_opened"`
	MythicCount int64     `bson:"mythic_count" json:"mythic_count"`
	RareCount   int64     `bson:"rare_count"   json:"rare_count"`
	MythicRate  float64   `bson:"mythic_rate"  json:"mythic_rate"`
	LuckScore   float64   `bson:"luck_score"   json:"luck_score"`
	UpdatedAt   time.Time `bson:"updated_at"   json:"updated_at"`
}
