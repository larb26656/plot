package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/larb26656/plot/backend/internal/modules/auth/domain"
	"github.com/larb26656/plot/backend/internal/platform/apperr"
	"github.com/larb26656/plot/backend/internal/platform/database"
	"github.com/larb26656/plot/backend/internal/testkit"
	"github.com/stretchr/testify/require"
)

func fixedAuthTime() time.Time {
	return time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
}

func authRepository(t *testing.T) (*Repository, context.Context) {
	t.Helper()
	pool := testkit.NewDatabase(t)
	return NewRepository(pool), context.Background()
}

func persistSession(t *testing.T, repo *Repository, ctx context.Context, now time.Time) *domain.Session {
	t.Helper()
	session := domain.NewSession(now)
	require.NoError(t, repo.CreateSession(ctx, session))
	return session
}

func persistRefreshToken(t *testing.T, repo *Repository, ctx context.Context, sessionID uuid.UUID, tokenHash string, expiresAt, now time.Time) *domain.RefreshToken {
	t.Helper()
	token := domain.NewRefreshToken(sessionID, tokenHash, expiresAt, now)
	require.NoError(t, repo.CreateRefreshToken(ctx, token))
	return token
}

func TestSQLiteRoundTripsAnAuthSession(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	now := fixedAuthTime()
	session := domain.NewSession(now)
	require.NoError(t, repo.CreateSession(ctx, session))

	// Act
	got, err := repo.GetSession(ctx, session.ID)

	// Assert
	require.NoError(t, err)
	require.Equal(t, session.ID, got.ID)
	require.Equal(t, session.CreatedAt.UnixNano(), got.CreatedAt.UnixNano())
	require.Nil(t, got.RevokedAt)
}

func TestSQLiteReturnsNotFoundForAMissingSession(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)

	// Act
	_, err := repo.GetSession(ctx, uuid.New())

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, apperr.ResourceNotFound.Code, failure.Code)
}

func TestSQLiteRevokeSessionPersistsRevokedAt(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	created := fixedAuthTime()
	revoked := created.Add(time.Hour)
	session := persistSession(t, repo, ctx, created)
	session.Revoke(revoked)

	// Act
	require.NoError(t, repo.RevokeSession(ctx, session))
	got, err := repo.GetSession(ctx, session.ID)

	// Assert
	require.NoError(t, err)
	require.NotNil(t, got.RevokedAt)
	require.Equal(t, revoked.UnixNano(), got.RevokedAt.UnixNano())
}

func TestSQLiteRevokeSessionIsIdempotentWhenAlreadyRevoked(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	now := fixedAuthTime()
	session := persistSession(t, repo, ctx, now)
	session.Revoke(now.Add(time.Minute))
	require.NoError(t, repo.RevokeSession(ctx, session))

	// Act
	err := repo.RevokeSession(ctx, session)

	// Assert
	require.NoError(t, err)
}

func TestSQLiteRevokeSessionIsIdempotentWhenSessionMissing(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	now := fixedAuthTime()
	unknown := domain.NewSession(now)
	unknown.Revoke(now)

	// Act
	err := repo.RevokeSession(ctx, unknown)

	// Assert
	require.NoError(t, err)
}

func TestSQLiteRoundTripsARefreshToken(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	now := fixedAuthTime()
	session := persistSession(t, repo, ctx, now)
	expires := now.Add(24 * time.Hour)
	token := domain.NewRefreshToken(session.ID, "hash-abc", expires, now)
	require.NoError(t, repo.CreateRefreshToken(ctx, token))

	// Act
	got, err := repo.GetRefreshTokenByHash(ctx, token.TokenHash)

	// Assert
	require.NoError(t, err)
	require.Equal(t, token.ID, got.ID)
	require.Equal(t, session.ID, got.SessionID)
	require.Equal(t, token.TokenHash, got.TokenHash)
	require.Equal(t, expires.UnixNano(), got.ExpiresAt.UnixNano())
	require.Equal(t, now.UnixNano(), got.CreatedAt.UnixNano())
	require.Nil(t, got.ReplacedByID)
}

func TestSQLiteReturnsNotFoundForAMissingRefreshToken(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)

	// Act
	_, err := repo.GetRefreshTokenByHash(ctx, "no-such-hash")

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, apperr.ResourceNotFound.Code, failure.Code)
}

func TestSQLiteRejectsDuplicateRefreshTokenHash(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	now := fixedAuthTime()
	session := persistSession(t, repo, ctx, now)
	expires := now.Add(24 * time.Hour)
	sharedHash := "shared-token-hash"
	_ = persistRefreshToken(t, repo, ctx, session.ID, sharedHash, expires, now)
	duplicate := domain.NewRefreshToken(session.ID, sharedHash, expires, now.Add(time.Second))

	// Act
	err := repo.CreateRefreshToken(ctx, duplicate)

	// Assert
	require.Error(t, err, "SQLite must enforce unique token_hash")
}

func TestSQLiteRejectsRefreshTokenForMissingSession(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	now := fixedAuthTime()
	token := domain.NewRefreshToken(uuid.New(), "orphan-hash", now.Add(time.Hour), now)

	// Act
	err := repo.CreateRefreshToken(ctx, token)

	// Assert
	require.Error(t, err, "SQLite must enforce session_id foreign key")
}

func TestSQLiteRejectsRefreshTokenWithoutSessionViaRawInsert(t *testing.T) {
	// Arrange
	pool := testkit.NewDatabase(t)
	now := fixedAuthTime().UnixNano()

	// Act
	_, err := pool.ExecContext(context.Background(),
		`INSERT INTO auth_refresh_tokens (id, session_id, token_hash, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		uuid.NewString(), uuid.NewString(), "raw-orphan", now, now)

	// Assert
	require.Error(t, err, "SQLite must enforce session_id foreign key")
}

func TestSQLiteMarkRefreshTokenReplacedPersistsReplacedByID(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	now := fixedAuthTime()
	session := persistSession(t, repo, ctx, now)
	expires := now.Add(24 * time.Hour)
	current := persistRefreshToken(t, repo, ctx, session.ID, "current-hash", expires, now)
	next := persistRefreshToken(t, repo, ctx, session.ID, "next-hash", expires, now.Add(time.Second))
	current.MarkReplaced(next.ID)

	// Act
	require.NoError(t, repo.MarkRefreshTokenReplaced(ctx, current))
	got, err := repo.GetRefreshTokenByHash(ctx, current.TokenHash)

	// Assert
	require.NoError(t, err)
	require.NotNil(t, got.ReplacedByID)
	require.Equal(t, next.ID, *got.ReplacedByID)
}

func TestSQLiteMarkRefreshTokenReplacedReturnsConflictWhenAlreadyReplaced(t *testing.T) {
	// Arrange
	repo, ctx := authRepository(t)
	now := fixedAuthTime()
	session := persistSession(t, repo, ctx, now)
	expires := now.Add(24 * time.Hour)
	current := persistRefreshToken(t, repo, ctx, session.ID, "rotate-hash", expires, now)
	next := persistRefreshToken(t, repo, ctx, session.ID, "rotate-next", expires, now.Add(time.Second))
	current.MarkReplaced(next.ID)
	require.NoError(t, repo.MarkRefreshTokenReplaced(ctx, current))
	again := *current
	another := uuid.New()
	again.MarkReplaced(another)

	// Act
	err := repo.MarkRefreshTokenReplaced(ctx, &again)

	// Assert
	var failure *apperr.AppError
	require.ErrorAs(t, err, &failure)
	require.Equal(t, apperr.ResourceConflict.Code, failure.Code)
}

func TestSQLiteAuthStateSurvivesClosingAndReopeningTheDatabase(t *testing.T) {
	// Arrange
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "auth.db")
	pool, err := database.NewPool(ctx, path)
	require.NoError(t, err)
	testkit.Migrate(t, pool.DB)
	repo := NewRepository(pool)
	created := fixedAuthTime()
	revoked := created.Add(2 * time.Hour)
	session := domain.NewSession(created)
	require.NoError(t, repo.CreateSession(ctx, session))
	session.Revoke(revoked)
	require.NoError(t, repo.RevokeSession(ctx, session))
	token := domain.NewRefreshToken(session.ID, "reopen-hash", created.Add(24*time.Hour), created)
	require.NoError(t, repo.CreateRefreshToken(ctx, token))
	require.NoError(t, pool.Close())

	// Act
	pool, err = database.NewPool(ctx, path)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, pool.Close()) })
	gotSession, err := NewRepository(pool).GetSession(ctx, session.ID)
	gotToken, errToken := NewRepository(pool).GetRefreshTokenByHash(ctx, token.TokenHash)

	// Assert
	require.NoError(t, err)
	require.NotNil(t, gotSession.RevokedAt)
	require.Equal(t, revoked.UnixNano(), gotSession.RevokedAt.UnixNano())
	require.NoError(t, errToken)
	require.Equal(t, token.ID, gotToken.ID)
}
