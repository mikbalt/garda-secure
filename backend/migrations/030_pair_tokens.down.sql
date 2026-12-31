-- rollback: lossy
-- loses: every pair token (open QRs stop working; paired tablets keep their devices row and credential).
DROP TABLE pair_tokens;
