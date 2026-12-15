-- Preserve customized site names and repair the two names shipped in earlier OA pilot volumes.
UPDATE sys_site_config SET site_name='OA'
WHERE HEX(site_name) IN ('E8A18CE7AE80204F41','C3A8C2A1C592C3A7C2AEE282AC204F41');
UPDATE sys_user SET nickname='办公管理员'
WHERE id=1 AND username='admin' AND HEX(nickname)='C3A5C5A0C5BEC3A5E280A6C2ACC3A7C2AEC2A1C3A7C290E280A0C3A5E28098CB9C';
