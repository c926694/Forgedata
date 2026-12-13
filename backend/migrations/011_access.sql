CREATE TABLE service_tokens(
 digest BINARY(32) PRIMARY KEY COMMENT '服务凭据摘要',
 tenant_id CHAR(36) NOT NULL COMMENT '签发工作区',
 account_id CHAR(36) NOT NULL COMMENT '服务账号',
 expires_at DATETIME NOT NULL COMMENT '到期时间'
) COMMENT='MCP 服务访问凭据';
CREATE TABLE access_requests(
 id CHAR(36) PRIMARY KEY COMMENT '申请编号',
 tenant_id CHAR(36) NOT NULL COMMENT '工作区',
 account_id CHAR(36) NOT NULL COMMENT '申请账号',
 dataset_id CHAR(36) NOT NULL COMMENT '申请数据集',
 stores JSON NOT NULL COMMENT '申请门店范围',
 reason TEXT NOT NULL COMMENT '申请原因',
 status VARCHAR(20) DEFAULT 'pending' COMMENT '审批状态',
 reviewer CHAR(36) COMMENT '审批人'
) COMMENT='数据访问申请';
CREATE TABLE assignments(
 tenant_id CHAR(36) NOT NULL COMMENT '工作区',
 asset VARCHAR(120) NOT NULL COMMENT '数据资产',
 domain VARCHAR(120) NOT NULL COMMENT '业务域',
 process VARCHAR(120) NOT NULL COMMENT '业务过程',
 owner CHAR(36) NOT NULL COMMENT '负责人',
 PRIMARY KEY(tenant_id,asset)
) COMMENT='资产负责人';
