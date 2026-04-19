-- Migration to add email verification
ALTER TABLE users ADD COLUMN verification_token VARCHAR(32);
-- Existing users are assumed verified
UPDATE users SET status = 1 WHERE status IS NULL OR status = 0;
