CREATE TABLE accounts (
 id CHAR(36) PRIMARY KEY COMMENT '账号编号',
 username VARCHAR(100) NOT NULL UNIQUE COMMENT '登录名',
 display_name VARCHAR(100) NOT NULL COMMENT '显示名称',
 password_hash VARBINARY(100) NOT NULL COMMENT 'bcrypt 密码摘要',
 enabled BOOLEAN NOT NULL DEFAULT TRUE COMMENT '允许登录'
) COMMENT='用户账号';
CREATE TABLE tenants (
 id CHAR(36) PRIMARY KEY COMMENT '租户编号',
 name VARCHAR(100) NOT NULL UNIQUE COMMENT '工作区名称'
) COMMENT='租户';
CREATE TABLE memberships (
 account_id CHAR(36) NOT NULL COMMENT '账号编号',
 tenant_id CHAR(36) NOT NULL COMMENT '租户编号',
 role VARCHAR(20) NOT NULL COMMENT 'admin、analyst 或 service',
 permissions JSON NOT NULL COMMENT '按数据集分配的门店范围，空数组表示全部门店',
 PRIMARY KEY(account_id,tenant_id)
) COMMENT='工作区成员权限';
CREATE TABLE sessions (
 digest BINARY(32) PRIMARY KEY COMMENT '登录凭据摘要',
 account_id CHAR(36) NOT NULL COMMENT '登录账号',
 expires_at DATETIME NOT NULL COMMENT '会话过期时间', INDEX(expires_at)
) COMMENT='登录会话';
CREATE TABLE conversations (
 id CHAR(36) PRIMARY KEY COMMENT '对话编号',
 tenant_id CHAR(36) NOT NULL COMMENT '工作区',
 account_id CHAR(36) NOT NULL COMMENT '创建者',
 title VARCHAR(100) NOT NULL COMMENT '会话标题',
 active_run CHAR(36) COMMENT '正在执行的问数编号',
 updated_at DATETIME(6) DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6) COMMENT '最后活动时间',
 INDEX(tenant_id,account_id,updated_at)
) COMMENT='问数对话';
CREATE TABLE datasets (
 id CHAR(36) PRIMARY KEY COMMENT '数据集编号',
 tenant_id CHAR(36) NOT NULL COMMENT '工作区',
 name VARCHAR(140) NOT NULL COMMENT '数据集名称',
 source_uri VARCHAR(1024) NOT NULL COMMENT '数据来源说明',
 active_batch CHAR(36) COMMENT '当前已发布批次',
 last_published_at DATETIME COMMENT '最近发布时刻',
 UNIQUE(tenant_id,name)
) COMMENT='数据集';
CREATE TABLE retail_lines (
 id BIGINT UNSIGNED AUTO_INCREMENT PRIMARY KEY COMMENT '交易行编号',
 batch_id CHAR(36) NOT NULL COMMENT '所属数据批次',
 order_id VARCHAR(80) NOT NULL COMMENT '原始订单号',
 store VARCHAR(160) NOT NULL COMMENT '门店',
 country VARCHAR(160) NOT NULL COMMENT '国家或地区',
 sku VARCHAR(80) NOT NULL COMMENT '商品编码',
 product VARCHAR(512) NOT NULL COMMENT '商品名称',
 channel VARCHAR(100) NOT NULL COMMENT '渠道',
 occurred_on DATE NOT NULL COMMENT '交易日期',
 quantity BIGINT NOT NULL COMMENT '销售件数，负数表示退款',
 unit_price DECIMAL(20,6) NOT NULL COMMENT '单价',
 INDEX(batch_id,occurred_on), INDEX(batch_id,country)
) COMMENT='零售交易明细';
