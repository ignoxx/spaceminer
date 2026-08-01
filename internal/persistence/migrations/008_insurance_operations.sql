CREATE TABLE insurance_operations (
  operation_id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL,
  ship_id TEXT NOT NULL,
  cost INTEGER NOT NULL,
  credits_result INTEGER NOT NULL
);
