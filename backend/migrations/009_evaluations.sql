CREATE TABLE evaluations(
 id CHAR(36) PRIMARY KEY COMMENT '评测编号',
 tenant_id CHAR(36) NOT NULL COMMENT '工作区',
 account_id CHAR(36) NOT NULL COMMENT '执行人',
 dataset_id CHAR(36) NOT NULL COMMENT '评测数据集',
 batch_id CHAR(36) NOT NULL COMMENT '固定批次',
 name VARCHAR(160) NOT NULL COMMENT '评测名称',
 cases JSON NOT NULL COMMENT '多轮问题与预期结果',
 status VARCHAR(20) NOT NULL COMMENT '排队、执行、完成或失败',
 report JSON COMMENT '逐轮验证结果',
 error TEXT COMMENT '失败原因',
 created_at DATETIME DEFAULT CURRENT_TIMESTAMP COMMENT '提交时间',
 finished_at DATETIME COMMENT '完成时间',
 INDEX(tenant_id,created_at)
) COMMENT='Agent 回归评测';
