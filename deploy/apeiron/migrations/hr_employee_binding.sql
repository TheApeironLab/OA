-- Derive the new routes from existing employee add/edit grants. No user or
-- department assignments are created by an upgrade.
START TRANSACTION;
CREATE TEMPORARY TABLE vasi_hr_routes (route VARCHAR(160), verb VARCHAR(8), perm VARCHAR(80), label VARCHAR(80));
INSERT INTO vasi_hr_routes VALUES
 ('/hrm/pending-vasi-accounts','GET','hrm:employee:add','待建档的 Vasi 成员'),
 ('/hrm/pending-vasi-accounts','GET','hrm:employee:edit','待建档的 Vasi 成员'),
 ('/hrm/employees/:id/vasi-account','PUT','hrm:employee:edit','关联 Vasi 成员与员工档案');
INSERT INTO sys_api(path,method,`group`,description,created_at,updated_at)
 SELECT DISTINCT x.route,x.verb,'员工管理',x.label,NOW(),NOW() FROM vasi_hr_routes x
 WHERE NOT EXISTS(SELECT 1 FROM sys_api a WHERE a.path=x.route AND a.method=x.verb AND a.deleted_at IS NULL);
INSERT IGNORE INTO sys_menu_api(sys_menu_id,sys_api_id)
 SELECT m.id,a.id FROM vasi_hr_routes x JOIN sys_menu m ON m.permission=x.perm AND m.deleted_at IS NULL
 JOIN sys_api a ON a.path=x.route AND a.method=x.verb AND a.deleted_at IS NULL;
INSERT INTO casbin_rule(ptype,v0,v1,v2)
 SELECT DISTINCT 'p',r.code,a.path,a.method FROM vasi_hr_routes x
 JOIN sys_api a ON a.path=x.route AND a.method=x.verb AND a.deleted_at IS NULL
 JOIN sys_menu_api ma ON ma.sys_api_id=a.id
 JOIN sys_menu m ON m.id=ma.sys_menu_id AND m.deleted_at IS NULL AND m.status=1 AND m.permission=x.perm
 JOIN sys_role_menu rm ON rm.sys_menu_id=m.id JOIN sys_role r ON r.id=rm.sys_role_id AND r.deleted_at IS NULL
 WHERE NOT EXISTS(SELECT 1 FROM casbin_rule c WHERE c.ptype='p' AND c.v0=r.code AND c.v1=a.path AND c.v2=a.method);
DROP TEMPORARY TABLE vasi_hr_routes;
COMMIT;
