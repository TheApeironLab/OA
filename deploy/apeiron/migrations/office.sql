-- Upgrade existing volumes without reassigning any people or enabling a flow.
SET @office_column = IF(EXISTS(SELECT 1 FROM information_schema.columns
 WHERE table_schema=DATABASE() AND table_name='sys_attachment' AND column_name='kind'),
 'SELECT 1','ALTER TABLE sys_attachment ADD COLUMN kind VARCHAR(32) NULL');
PREPARE add_kind FROM @office_column;
EXECUTE add_kind;
DEALLOCATE PREPARE add_kind;

START TRANSACTION;
INSERT INTO sys_role (name,code,status,data_scope,created_at,updated_at)
 SELECT defs.name,defs.code,1,5,NOW(),NOW() FROM
 (SELECT 'OA 出纳' name,'oa_cashier' code UNION ALL SELECT '印章台账管理员','oa_seal_admin') defs
 WHERE NOT EXISTS (SELECT 1 FROM sys_role r WHERE r.code=defs.code);
SET @office_root = (SELECT parent_id FROM sys_menu WHERE path='/oa/expense' AND deleted_at IS NULL LIMIT 1);
INSERT INTO sys_menu(parent_id,name,path,component,icon,sort,type,permission,visible,status,created_at,updated_at)
 SELECT @office_root,'请款申请','/oa/payments','oa/payment/index','PayCircleOutlined',2,1,'oa:payment:list',1,1,NOW(),NOW()
 WHERE NOT EXISTS (SELECT 1 FROM sys_menu WHERE path='/oa/payments' AND deleted_at IS NULL);
SET @payment_menu=(SELECT id FROM sys_menu WHERE path='/oa/payments' AND deleted_at IS NULL LIMIT 1);
INSERT IGNORE INTO sys_role_menu(sys_role_id,sys_menu_id)
 SELECT rm.sys_role_id,@payment_menu FROM sys_role_menu rm JOIN sys_menu m ON m.id=rm.sys_menu_id WHERE m.path='/oa/expense';
INSERT IGNORE INTO sys_role_menu(sys_role_id,sys_menu_id)
 SELECT r.id,m.id FROM sys_role r JOIN sys_menu m WHERE
 (r.code='oa_cashier' AND (m.id=@office_root OR m.path IN ('/oa/expense','/oa/payments') OR m.permission='oa:expense:pay'))
 OR (r.code='oa_seal_admin' AND (m.id=@office_root OR m.path='/oa/seal' OR m.permission IN ('oa:seal:add','oa:seal:edit','oa:seal:delete')));

CREATE TEMPORARY TABLE oa_route_seed (route VARCHAR(160), verb VARCHAR(8), perm VARCHAR(80), label VARCHAR(80));
INSERT INTO oa_route_seed VALUES
 ('/oa/payment-requests','GET','oa:payment:list','请款列表'),
 ('/oa/payment-requests','POST','oa:payment:list','新增请款'),
 ('/oa/payment-requests/:id','GET','oa:payment:list','请款详情'),
 ('/oa/payment-requests/:id','PUT','oa:payment:list','修改请款草稿'),
 ('/oa/payment-requests/:id/submissions/:instance','GET','oa:payment:list','请款送审快照'),
 ('/oa/payment-requests/:id/submissions/:instance/evidence/:attachment/sign','GET','oa:payment:list','请款送审附件'),
 ('/oa/payment-requests/:id/mark-paid','POST','oa:expense:pay','请款付款登记'),
 ('/oa/payment-requests/:id/return','POST','oa:expense:pay','请款付款退回'),
 ('/oa/expenses/:id/mark-paid','POST','oa:expense:pay','报销付款登记'),
 ('/oa/expenses/:id/submissions/:instance','GET','oa:expense:list','报销送审快照'),
 ('/oa/expenses/:id/submissions/:instance/evidence/:attachment/sign','GET','oa:expense:list','报销送审附件'),
 ('/oa/evidence/:type/:id','POST','oa:payment:list','上传财务凭证'),
 ('/oa/evidence/:type/:id','POST','oa:expense:list','上传财务凭证'),
 ('/oa/seal-applications/:id/documents','POST','oa:seal:list','上传用印定稿'),
 ('/oa/seal-applications/:id/documents/:version','GET','oa:seal:list','下载用印定稿'),
 ('/oa/seal-applications/:id/submissions/:instance','GET','oa:seal:list','用印送审版本'),
 ('/oa/seal-applications/:id/complete','POST','oa:seal:list','印章保管人登记用印');
INSERT INTO sys_api(path,method,`group`,description,created_at,updated_at)
 SELECT DISTINCT s.route,s.verb,'OA',s.label,NOW(),NOW() FROM oa_route_seed s
 WHERE NOT EXISTS(SELECT 1 FROM sys_api a WHERE a.path=s.route AND a.method=s.verb AND a.deleted_at IS NULL);
INSERT IGNORE INTO sys_menu_api(sys_menu_id,sys_api_id)
 SELECT m.id,a.id FROM oa_route_seed s JOIN sys_menu m ON m.permission=s.perm AND m.deleted_at IS NULL
 JOIN sys_api a ON a.path=s.route AND a.method=s.verb AND a.deleted_at IS NULL;
INSERT INTO casbin_rule(ptype,v0,v1,v2)
 SELECT DISTINCT 'p',r.code,a.path,a.method FROM sys_role r JOIN sys_role_menu rm ON r.id=rm.sys_role_id
 JOIN sys_menu_api ma ON ma.sys_menu_id=rm.sys_menu_id JOIN sys_api a ON a.id=ma.sys_api_id
 WHERE r.deleted_at IS NULL AND a.deleted_at IS NULL
 AND (EXISTS (SELECT 1 FROM oa_route_seed s WHERE s.route=a.path AND s.verb=a.method) OR r.code IN ('oa_cashier','oa_seal_admin'))
 AND NOT EXISTS(SELECT 1 FROM casbin_rule c WHERE c.ptype='p' AND c.v0=r.code AND c.v1=a.path AND c.v2=a.method);
DROP TEMPORARY TABLE oa_route_seed;
COMMIT;
