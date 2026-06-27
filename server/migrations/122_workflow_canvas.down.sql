DROP INDEX IF EXISTS idx_agent_task_queue_workflow_step;
DROP INDEX IF EXISTS idx_agent_task_queue_workflow_run;

ALTER TABLE agent_task_queue
    DROP COLUMN IF EXISTS workflow_run_step_id,
    DROP COLUMN IF EXISTS workflow_run_id;

DROP TABLE IF EXISTS workflow_run_step;
DROP TABLE IF EXISTS workflow_run;
DROP TABLE IF EXISTS workflow;
