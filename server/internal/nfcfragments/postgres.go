package nfcfragments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type postgresStore struct {
	db *sql.DB
}

func (s postgresStore) record(ctx context.Context, userID UserID, fragmentID FragmentID) (CollectionResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return CollectionResult{}, fmt.Errorf("begin NFC fragment transaction: %w", err)
	}
	defer tx.Rollback()

	// Serialize collection writes per participant. This keeps the 11/13 and
	// 13/13 transition correct when separate cards are scanned concurrently.
	var lockedUserID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, string(userID)).Scan(&lockedUserID)
	if errors.Is(err, sql.ErrNoRows) {
		return CollectionResult{}, ErrUnknownUser
	}
	if err != nil {
		return CollectionResult{}, fmt.Errorf("lock NFC collector: %w", err)
	}

	result := CollectionResult{}
	var method string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO user_nfc_fragment_acquisitions (user_id, fragment_id, acquisition_method)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, fragment_id) DO NOTHING
		RETURNING acquisition_method, acquired_at`, string(userID), int16(fragmentID), fragmentAcquisitionMethod).
		Scan(&method, &result.Fragment.AcquiredAt)
	if err == nil {
		result.NewlyCollected = true
	} else if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, `
			SELECT acquisition_method, acquired_at
			FROM user_nfc_fragment_acquisitions
			WHERE user_id = $1 AND fragment_id = $2`, string(userID), int16(fragmentID)).
			Scan(&method, &result.Fragment.AcquiredAt)
	}
	if err != nil {
		return CollectionResult{}, fmt.Errorf("record NFC fragment: %w", err)
	}
	result.Fragment.FragmentID = fragmentID
	result.Fragment.Method = method

	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM user_nfc_fragment_acquisitions WHERE user_id = $1`, string(userID)).
		Scan(&result.CollectedCount); err != nil {
		return CollectionResult{}, fmt.Errorf("count NFC fragments: %w", err)
	}

	if result.CollectedCount >= 11 {
		award, created, err := insertReward(ctx, tx, userID, BadgeRewardID, badgeThresholdMethod)
		if err != nil {
			return CollectionResult{}, err
		}
		if created {
			result.NewlyAwarded = append(result.NewlyAwarded, award)
		}
	}
	if result.CollectedCount >= FragmentCount {
		award, created, err := insertReward(ctx, tx, userID, AchievementRewardID, achievementThresholdMethod)
		if err != nil {
			return CollectionResult{}, err
		}
		if created {
			result.NewlyAwarded = append(result.NewlyAwarded, award)
		}
	}

	if err := tx.Commit(); err != nil {
		return CollectionResult{}, fmt.Errorf("commit NFC fragment transaction: %w", err)
	}
	return result, nil
}

func (s postgresStore) collection(ctx context.Context, userID UserID) (CollectionSnapshot, error) {
	if s.db == nil || userID == "" {
		return CollectionSnapshot{}, ErrNotConfigured
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return CollectionSnapshot{}, fmt.Errorf("begin NFC collection read: %w", err)
	}
	defer tx.Rollback()

	var activeAttendeeID string
	err = tx.QueryRowContext(ctx, `
		SELECT id
		FROM users
		WHERE id = $1 AND role IN ('attendee','worker','admin') AND status = 'active'`, string(userID)).Scan(&activeAttendeeID)
	if errors.Is(err, sql.ErrNoRows) {
		return CollectionSnapshot{}, ErrUnknownUser
	}
	if err != nil {
		return CollectionSnapshot{}, fmt.Errorf("verify NFC collection owner: %w", err)
	}

	snapshot := CollectionSnapshot{
		Fragments: make([]FragmentAcquisition, 0, FragmentCount),
		Rewards:   make([]RewardAcquisition, 0, 2),
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT fragment_id, acquisition_method, acquired_at
		FROM user_nfc_fragment_acquisitions
		WHERE user_id = $1
		ORDER BY fragment_id`, string(userID))
	if err != nil {
		return CollectionSnapshot{}, fmt.Errorf("query NFC fragment collection: %w", err)
	}
	for rows.Next() {
		var fragment FragmentAcquisition
		var fragmentID int16
		if err := rows.Scan(&fragmentID, &fragment.Method, &fragment.AcquiredAt); err != nil {
			_ = rows.Close()
			return CollectionSnapshot{}, fmt.Errorf("read NFC fragment collection: %w", err)
		}
		fragment.FragmentID = FragmentID(fragmentID)
		fragment.AcquiredAt = fragment.AcquiredAt.UTC()
		snapshot.Fragments = append(snapshot.Fragments, fragment)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return CollectionSnapshot{}, fmt.Errorf("iterate NFC fragment collection: %w", err)
	}
	if err := rows.Close(); err != nil {
		return CollectionSnapshot{}, fmt.Errorf("close NFC fragment collection rows: %w", err)
	}
	snapshot.CollectedCount = len(snapshot.Fragments)

	rows, err = tx.QueryContext(ctx, `
		SELECT reward_id, acquisition_method, acquired_at
		FROM user_nfc_collection_rewards
		WHERE user_id = $1
		ORDER BY reward_id`, string(userID))
	if err != nil {
		return CollectionSnapshot{}, fmt.Errorf("query NFC collection rewards: %w", err)
	}
	for rows.Next() {
		var reward RewardAcquisition
		if err := rows.Scan(&reward.RewardID, &reward.Method, &reward.AcquiredAt); err != nil {
			_ = rows.Close()
			return CollectionSnapshot{}, fmt.Errorf("read NFC collection rewards: %w", err)
		}
		reward.AcquiredAt = reward.AcquiredAt.UTC()
		snapshot.Rewards = append(snapshot.Rewards, reward)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return CollectionSnapshot{}, fmt.Errorf("iterate NFC collection rewards: %w", err)
	}
	if err := rows.Close(); err != nil {
		return CollectionSnapshot{}, fmt.Errorf("close NFC collection reward rows: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return CollectionSnapshot{}, fmt.Errorf("commit NFC collection read: %w", err)
	}
	return snapshot, nil
}

func insertReward(ctx context.Context, tx *sql.Tx, userID UserID, rewardID, method string) (RewardAcquisition, bool, error) {
	var reward RewardAcquisition
	reward.RewardID = rewardID
	err := tx.QueryRowContext(ctx, `
		INSERT INTO user_nfc_collection_rewards (user_id, reward_id, acquisition_method)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, reward_id) DO NOTHING
		RETURNING acquisition_method, acquired_at`, string(userID), rewardID, method).
		Scan(&reward.Method, &reward.AcquiredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return RewardAcquisition{}, false, nil
	}
	if err != nil {
		return RewardAcquisition{}, false, fmt.Errorf("record NFC threshold reward %q: %w", rewardID, err)
	}
	return reward, true, nil
}
