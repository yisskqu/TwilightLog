-- +goose Up
-- The home page album section is curated by administrators: section copy,
-- display limit and the ordered album selection with optional per-card copy.
ALTER TABLE system_info
    ADD COLUMN home_albums_title text NOT NULL DEFAULT '留下的光',
    ADD COLUMN home_albums_subtitle text NOT NULL DEFAULT '',
    ADD COLUMN home_albums_description text NOT NULL DEFAULT '',
    ADD COLUMN home_albums_count integer NOT NULL DEFAULT 3
        CHECK (home_albums_count BETWEEN 0 AND 12);

CREATE TABLE home_albums (
    album_id uuid PRIMARY KEY REFERENCES albums (id) ON DELETE CASCADE,
    position integer NOT NULL CHECK (position > 0),
    title text NOT NULL DEFAULT '',
    subtitle text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX home_albums_position_uidx ON home_albums (position);

-- +goose Down
DROP TABLE home_albums;
ALTER TABLE system_info
    DROP COLUMN home_albums_count,
    DROP COLUMN home_albums_description,
    DROP COLUMN home_albums_subtitle,
    DROP COLUMN home_albums_title;
