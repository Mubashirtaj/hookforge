
CREATE TABLE IF NOT EXISTS users(
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS projects (
    id TEXT PRIMARY KEY,                 
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    api_key_hash TEXT NOT NULL UNIQUE,    
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS endpoints (
    id TEXT PRIMARY KEY,                
    project_id TEXT NOT NULL,
    target_url TEXT NOT NULL,
    secret_key TEXT NOT NULL,            
    event_types TEXT NOT NULL,            
    is_active INTEGER NOT NULL DEFAULT 1, 
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS events (
    id TEXT PRIMARY KEY,                  
    project_id TEXT NOT NULL,
    event_type TEXT NOT NULL,             
    payload TEXT NOT NULL,              
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS delivery_jobs (
    id TEXT PRIMARY KEY,                 
    project_id TEXT NOT NULL,
    event_id TEXT NOT NULL,
    endpoint_id TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending', 
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_retry_at DATETIME NOT NULL,    
    last_response_code INTEGER,
    last_error TEXT,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    FOREIGN KEY (project_id) REFERENCES projects(id) ON DELETE CASCADE,
    FOREIGN KEY (event_id) REFERENCES events(id) ON DELETE CASCADE,
    FOREIGN KEY (endpoint_id) REFERENCES endpoints(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_endpoints_project ON endpoints(project_id, is_active);
CREATE INDEX IF NOT EXISTS idx_events_project_created ON events(project_id, created_at);
CREATE INDEX IF NOT EXISTS idx_jobs_due ON delivery_jobs(status, next_retry_at);
CREATE INDEX IF NOT EXISTS idx_jobs_project ON delivery_jobs(project_id, event_id);
CREATE INDEX IF NOT EXISTS idx_jobs_project_created ON delivery_jobs(project_id, created_at);
CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
