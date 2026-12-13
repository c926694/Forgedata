CREATE TABLE catalogs (
 dataset_id CHAR(36) PRIMARY KEY COMMENT '数据集',
 revision INT NOT NULL DEFAULT 0 COMMENT '草稿版本',
 draft JSON NOT NULL COMMENT '可编辑目录',
 published JSON COMMENT '已发布目录',
 published_revision INT COMMENT '已发布版本'
) COMMENT='数据目录';
CREATE TABLE proposals (
 id CHAR(36) PRIMARY KEY COMMENT '建议编号',
 dataset_id CHAR(36) NOT NULL COMMENT '数据集',
 account_id CHAR(36) NOT NULL COMMENT '提交人',
 author VARCHAR(100) NOT NULL COMMENT '提交人姓名',
 target VARCHAR(200) COMMENT '建议主题',
 version INT DEFAULT 1 COMMENT '编辑版本',
 status VARCHAR(20) DEFAULT 'draft' COMMENT '审核状态',
 detail JSON NOT NULL COMMENT '原始目录、修改建议和对话',
 updated_at DATETIME DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP COMMENT '修改时间',
 INDEX(dataset_id,account_id)
) COMMENT='成员目录建议';
