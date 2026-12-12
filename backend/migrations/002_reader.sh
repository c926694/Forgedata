# 只读账号只能读取交易明细
[[ "$READER_PASSWORD" =~ ^[a-zA-Z0-9_]{20,}$ ]] || exit 1
MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot <<SQL
CREATE USER 'reader'@'%' IDENTIFIED BY '$READER_PASSWORD';
GRANT SELECT ON forgedata.retail_lines TO 'reader'@'%';
SQL
