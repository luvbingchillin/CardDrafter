package repository

import (
	"backend/internal/models"
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// AnalyticsRepository provides access to aggregated pack opening statistics and leaderboards.
type AnalyticsRepository struct {
	collection            *mongo.Collection
	leaderboardCollection *mongo.Collection
}

// NewAnalyticsRepository initializes an AnalyticsRepository targeting 'set_analytics' and 'luck_leaderboard'.
func NewAnalyticsRepository(db *mongo.Database) *AnalyticsRepository {
	return &AnalyticsRepository{
		collection:            db.Collection("set_analytics"),
		leaderboardCollection: db.Collection("luck_leaderboard"),
	}
}

// GetAnalyticsBySet retrieves pull analytics for a specific set code.
// If no packs have been opened for the set yet, it returns a zeroed struct instead of an error.
func (r *AnalyticsRepository) GetAnalyticsBySet(ctx context.Context, setCode string) (*models.SetAnalytics, error) {
	var analytics models.SetAnalytics
	err := r.collection.FindOne(ctx, bson.M{"set_code": setCode}).Decode(&analytics)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			// Graceful fallback for sets with 0 packs opened
			return &models.SetAnalytics{
				SetCode: setCode,
			}, nil
		}
		return nil, err
	}
	return &analytics, nil
}

// GetLuckLeaderboard retrieves top players from the materialized 'luck_leaderboard' collection.
func (r *AnalyticsRepository) GetLuckLeaderboard(ctx context.Context, limit int64) ([]models.LuckLeaderboardEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "luck_score", Value: -1}, {Key: "packs_opened", Value: -1}}).
		SetLimit(limit)

	cursor, err := r.leaderboardCollection.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to query luck_leaderboard: %w", err)
	}
	defer cursor.Close(ctx)

	entries := make([]models.LuckLeaderboardEntry, 0)
	if err := cursor.All(ctx, &entries); err != nil {
		return nil, fmt.Errorf("failed to decode luck_leaderboard entries: %w", err)
	}
	return entries, nil
}
