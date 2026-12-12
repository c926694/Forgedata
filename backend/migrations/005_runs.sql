CREATE TABLE runs (
 id CHAR(36) PRIMARY KEY COMMENT '本次执行编号',
 tenant_id CHAR(36) NOT NULL COMMENT '租户',
 account_id CHAR(36) NOT NULL COMMENT '发起账号',
 conversation_id CHAR(36) COMMENT '所属问数会话，编程助手为空',
 dataset_id CHAR(36) NOT NULL COMMENT '数据集',
 batch_id CHAR(36) NOT NULL COMMENT '执行时的数据版本',
 access_scope CHAR(64) NOT NULL COMMENT '执行时授权范围的摘要',
 question TEXT NOT NULL COMMENT '原始请求',
 status VARCHAR(24) NOT NULL COMMENT '执行状态',
 intent VARCHAR(40) COMMENT '用户意图',
 events JSON NOT NULL COMMENT '按时间保存的执行事件',
 result JSON COMMENT '回答与查询表格',
 evidence JSON COMMENT '查询语句、耗时与样本',
 created_at DATETIME(6) DEFAULT CURRENT_TIMESTAMP(6) COMMENT '开始时间',
 finished_at DATETIME(6) COMMENT '完成时间',
 INDEX(tenant_id,account_id,conversation_id,created_at)
) COMMENT='Agent 执行记录';
