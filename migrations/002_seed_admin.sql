USE furnilog;

INSERT INTO users (name, email, password_hash, role)
VALUES (
  'Administrator',
  'admin@furnilog.com',
  '$2y$12$y4C3kFpIP1MlfcahPx2xee.ZYWg9lay2I17mX42tPIueFd6ri0Ud2',
  'admin'
)
ON DUPLICATE KEY UPDATE email = VALUES(email);
