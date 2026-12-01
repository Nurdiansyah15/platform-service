-- open: langganan tidak membatasi apa pun. subscription: batas langganan ditegakkan platform.
ALTER TABLE solutions
    ADD COLUMN access_mode VARCHAR(20) NOT NULL DEFAULT 'open',
    ADD CONSTRAINT ck_solutions_access_mode CHECK (access_mode IN ('open', 'subscription'));
