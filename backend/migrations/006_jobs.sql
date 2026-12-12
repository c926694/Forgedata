CREATE TABLE jobs (
 id CHAR(36) PRIMARY KEY COMMENT '任务版本',
 tenant_id CHAR(36) NOT NULL COMMENT '工作区',
 dataset_id CHAR(36) NOT NULL COMMENT '输入数据集',
 account_id CHAR(36) NOT NULL COMMENT '任务作者',
 name VARCHAR(120) NOT NULL COMMENT '同名任务按版本管理',
 layer VARCHAR(40) NOT NULL COMMENT '数据分层',
 sql_text TEXT NOT NULL COMMENT '只读任务脚本',
 parent_id CHAR(36) COMMENT '依赖的上游版本',
 previous_id CHAR(36) COMMENT '上一版本',
 schedule_hour TINYINT COMMENT '上海时间每日执行小时，空值表示手动',
 min_rows INT NOT NULL COMMENT '验收最低行数',
 state VARCHAR(20) NOT NULL COMMENT '草稿、上线或归档',
 created_at DATETIME(6) DEFAULT CURRENT_TIMESTAMP(6) COMMENT '版本创建时间',
 INDEX(dataset_id,name,created_at)
) COMMENT='开发任务版本';
CREATE TABLE attempts (
 id CHAR(36) PRIMARY KEY COMMENT '任务执行编号',
 job_id CHAR(36) NOT NULL COMMENT '使用的任务版本',
 business_day DATE NOT NULL COMMENT '业务日期',
 state VARCHAR(20) NOT NULL COMMENT '执行状态',
 started_at DATETIME(6) DEFAULT CURRENT_TIMESTAMP(6) COMMENT '提交时间',
 finished_at DATETIME(6) COMMENT '结束时间',
 result JSON COMMENT '查询产出',
 error TEXT COMMENT '失败原因',
 proposal TEXT COMMENT 'AI 排查方案',
 reviewer CHAR(36) COMMENT '复核账号',
 retry_of CHAR(36) COMMENT '原失败实例',
 scheduled BOOLEAN COMMENT '自动调度任务为真，手动任务为空',
 UNIQUE(job_id,business_day,scheduled),
 INDEX(job_id,started_at)
) COMMENT='任务执行历史';
