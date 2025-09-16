CREATE DATABASE IF NOT EXISTS todoapp;
USE todoapp;

CREATE TABLE todos (
    id INT AUTO_INCREMENT PRIMARY KEY,
    title VARCHAR(255) NOT NULL,
    description TEXT,
    created_at DATETIME(6) NOT NULL
);
