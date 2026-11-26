package jumpserver

import "testing"

func TestJumpserverReadOnlyDiagnosticsSkipReview(t *testing.T) {
	for _, command := range []string{
		"hostname",
		"printf '%s\\n' '=== hostname ==='; hostname",
		"hostname; uname -a; uptime; nproc; free -h; df -hT; ip -brief address",
		"journalctl -u app --since '30 minutes ago' -n 100 --no-pager",
		"docker logs --tail 100 app 2>&1 | grep -i error || true",
		"docker inspect app | grep -E 'Source|Destination'; ss -lnt | grep 5432 || true",
		"find /srv/app -maxdepth 3 -name '*.log' -type f",
		"sed -n '1,35p' /data/app/docker-compose.prod.yml",
		"docker exec -u postgres starai-postgres-1 psql -U starai -d starai -tAc 'select 1'",
		"docker exec -u postgres starai-postgres-1 psql -X -U starai -d starai -tAc 'select count(*) from users; select current_database();'",
		"psql -X --dbname starai --command='SHOW server_version'",
		"psql -X -c \"select 'delete from users' as example\"",
		"sh -c 'hostname; uptime'",
		`psql -X -c "select column_name || '|' || data_type from information_schema.columns where table_name='users'"`,
		`psql -X -c "select table_name from information_schema.tables where table_name ~* '(user|member|account)'"`,
		`psql -X -c "select id::text, to_char(created_at at time zone 'Asia/Shanghai','YYYY-MM-DD'), string_agg(nickname, ',') from users group by id,created_at"`,
		`psql -X -c "with records as (select * from users) select count(*) from records"`,
		"cat /var/log/app.log 2>/dev/null",
	} {
		t.Run(command, func(t *testing.T) {
			if RequiresReview(Request{Type: "logs", Command: command}) {
				t.Fatal("read-only diagnostic unexpectedly requires review")
			}
		})
	}
}

func TestJumpserverChangesAndUnknownScriptsRequireReview(t *testing.T) {
	for _, command := range []string{
		`psql -X -c "with deleted as (delete from users returning *) select count(*) from deleted"`,
		`psql -X -c "select public.count(*) from users"`,
		`psql -X -c "select id::public.custom_type from users"`,
		`psql -X -c "select id operator(public.+) 1 from users"`,
		"rm -rf /data", "reboot", "systemctl restart postgres", "chmod 777 /data",
		"docker run -p 5432:5432 postgres", "docker restart postgres", "docker compose up -d",
		"docker exec postgres psql -c 'drop table users'",
		"docker exec postgres psql -tAc 'select 1; delete from users'",
		"psql -c 'select pg_terminate_backend(1)'", "psql -c 'select nextval(\"seq\")'",
		"psql -c 'select dangerous_function()'", "psql -c 'select 危险函数()'",
		"psql -c 'select \"danger\"()'", "psql -c 'select 1 into backup'",
		"psql -c 'select * from users for update'", "psql -f script.sql",
		"psql -c '\\! reboot'", "psql -c 'select 1' -o /etc/config",
		"psql -c 'select 1' -c 'update users set active=false'",
		"hostname new-name", "hostname -F /tmp/name", "ip link set eth0 down",
		"ss -K dst 10.0.0.1", "ss -ntK", "ss --kill", "journalctl --smart-relinquish-var",
		"ss --kil", "journalctl --rot", "printf '%5n' PATH; hostname",
		"journalctl --vacuum-time=1s", "find /tmp -delete", "find /tmp -exec rm '{}' ';'",
		"sed -n '1e reboot' /tmp/file", "sed -n '1,35p' -e 'e reboot' file",
		"sed -i 's/a/b/' /etc/config", "cat /tmp/file > /etc/config",
		"hostname; rm -rf /data", "echo $(reboot)", "echo `reboot`", "echo <(reboot)",
		"sh -c 'hostname; reboot'", "bash /tmp/script.sh", "./hostname",
		"LD_PRELOAD=/tmp/hook.so hostname", "docker exec --privileged app hostname",
		"psql -c \"select 1\" &", "hostname > >(sh)", "cat <<EOF\nhello\nEOF",
	} {
		t.Run(command, func(t *testing.T) {
			if !RequiresReview(Request{Type: "logs", Command: command}) {
				t.Fatal("state-changing or unclassified command bypassed review")
			}
		})
	}
	if RequiresReview(Request{Type: "logs", LogFile: "/var/log/app.log"}) {
		t.Fatal("validated structured log request should run directly")
	}
	if !RequiresReview(Request{Type: "deploy", Version: "v1"}) {
		t.Fatal("deployment script requires review")
	}
}
