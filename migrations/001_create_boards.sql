-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS boards (
    id               VARCHAR(50)  PRIMARY KEY,
    name             VARCHAR(255) NOT NULL UNIQUE,
    description      TEXT,
    created_at       TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    schedule_type    VARCHAR(50),
    interval_seconds INTEGER,
    next_reset_at    TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_boards_created_at
    ON boards (created_at DESC);

CREATE INDEX IF NOT EXISTS idx_boards_next_reset_at
    ON boards (next_reset_at)
    WHERE next_reset_at IS NOT NULL;

-- Scores are the source of truth for durability; Redis ZSET is the ranking layer.
-- ON DELETE CASCADE ensures scores are removed if a board is ever deleted.
CREATE TABLE IF NOT EXISTS scores (
    board_id   VARCHAR(50)  NOT NULL REFERENCES boards(id) ON DELETE CASCADE,
    user_id    VARCHAR(255) NOT NULL,
    score      BIGINT       NOT NULL,
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    PRIMARY KEY (board_id, user_id)
);

-- Covers DELETE FROM scores WHERE board_id = $1 (board reset)
-- and future reads ordered by score within a board.
CREATE INDEX IF NOT EXISTS idx_scores_board_score
    ON scores (board_id, score DESC);
-- +goose StatementEnd
