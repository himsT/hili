DROP FUNCTION IF EXISTS video_comments_page(BIGINT, TEXT[], TEXT[], TEXT, INT, INT);
DROP FUNCTION IF EXISTS video_comment_replies(BIGINT[], TEXT[], TEXT[]);
DROP FUNCTION IF EXISTS comment_like_count(BIGINT);
DROP TABLE IF EXISTS comment_likes;
