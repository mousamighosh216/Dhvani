ALTER TABLE songs 
ADD COLUMN  youtube_url TEXT;

CREATE INDEX idx_songs_yt_url ON songs( youtube_url)
WHERE  youtube_url IS NOT NULL;