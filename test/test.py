import re
import json
import socket
import ssl
import time
from os.path import dirname, join
from subprocess import check_output

import pytest
import requests
from requests.adapters import HTTPAdapter
from requests.packages.urllib3.exceptions import InsecureRequestWarning
from syncloudlib.http import wait_for_response
from syncloudlib.integration.hosts import add_host_alias
from syncloudlib.integration.installer import local_install
from syncloudlib.integration.loop import loop_device_cleanup
from syncloudlib.integration.ssh import run_ssh

requests.packages.urllib3.disable_warnings(InsecureRequestWarning)

DIR = dirname(__file__)
TMP_DIR = '/tmp/syncloud'
DEFAULT_LOGS_SSH_PASSWORD = "syncloud"
LOGS_SSH_PASSWORD = DEFAULT_LOGS_SSH_PASSWORD


@pytest.fixture(scope="session")
def app_data_dir():
    return '/var/snap/{0}/common'.format('app')


@pytest.fixture(scope="session")
def module_setup(request, data_dir, device, app_dir, artifact_dir):
    def module_teardown():
        device.scp_from_device('{0}/config'.format(data_dir), artifact_dir)
        device.scp_from_device('{0}/config.runtime'.format(data_dir), artifact_dir)
        device.run_ssh('journalctl > {0}/journalctl.log'.format(TMP_DIR), throw=False)
        device.run_ssh('snap run platform.cli ipv4 public > {0}/cli.ipv4.public.log'.format(TMP_DIR), throw=False)
        device.run_ssh('snap run platform.cli config list > {0}/cli.config.list.log'.format(TMP_DIR), throw=False)
        device.run_ssh('ps auxfw > {0}/ps.log'.format(TMP_DIR), throw=False)
        device.run_ssh('cp /var/snap/platform/current/config/authelia/config.yml {0}/authelia.config.yml.log'.format(TMP_DIR), throw=False)
        device.run_ssh('ls -la /var/snap/platform/common/ > {0}/snap.common.ls.log'.format(TMP_DIR), throw=False)
        device.run_ssh('ls -la /var/snap/platform/current/ > {0}/snap.data.ls.log'.format(TMP_DIR), throw=False)
        device.run_ssh('ls -la /snap/platform/current/ > {0}/snap.ls.log'.format(TMP_DIR), throw=False)
        device.run_ssh('ls -la {0}/www > {1}/app.www.ls.log'.format(app_dir, TMP_DIR), throw=False)
        device.run_ssh('ls -la /data/platform/backup > {0}/data.platform.backup.ls.log'.format(TMP_DIR), throw=False)
        device.run_ssh('df -h > {0}/df.log'.format(TMP_DIR), throw=False)
        device.scp_from_device('{0}/*'.format(TMP_DIR), artifact_dir)
        device.scp_from_device('{0}/log/*'.format(data_dir), artifact_dir)
        check_output('chmod -R a+r {0}'.format(artifact_dir), shell=True)

    request.addfinalizer(module_teardown)


def test_start(module_setup, device, app, domain, device_host, full_domain):
    add_host_alias(app, device_host, full_domain)
    add_host_alias(app, device_host, domain)
    add_host_alias("app", device_host, domain)
    add_host_alias("testapp", device_host, full_domain)
    add_host_alias("streamapp", device_host, full_domain)
    add_host_alias("www", device_host, full_domain)
    device.run_ssh("echo '127.0.0.1 auth.{0}' >> /etc/hosts".format(full_domain))
    device.run_ssh('mkdir {0}'.format(TMP_DIR), throw=False)
    device.run_ssh('date', retries=100, throw=True)
    device.scp_to_device(DIR, '/', throw=True)
    device.run_ssh('/test/install-snapd.sh', throw=True)
    device.run_ssh('mkdir /etc/syncloud', throw=True)
    device.run_ssh('rm -rf /usr/lib/sasl2', throw=True)
    device.scp_to_device(join(DIR, 'id.cfg'), '/etc/syncloud', throw=True)
    device.run_ssh('mkdir /log', throw=True)
    

def test_install(app_archive_path, device_host):
    local_install(device_host, DEFAULT_LOGS_SSH_PASSWORD, app_archive_path)


def test_ca_certificates(device_host):
    output = run_ssh(device_host, '/test/ca-certificates.sh', password=DEFAULT_LOGS_SSH_PASSWORD)
    assert output.strip() == '', output


def test_https_port_validation_url(device_host):
    response = requests.get('https://{0}/ping'.format(device_host), allow_redirects=False, verify=False)
    assert response.status_code == 200
    assert response.text == 'OK'


def test_non_activated_device_login_redirect_to_activation(full_domain):
    def login():
        response = requests.get('https://{0}/rest/oidc/login'.format(full_domain), verify=False)
        if response.status_code != 501:
            raise Exception()
    retry(login)


def test_activation_status_false(device_host):
    response = requests.get('https://{0}/rest/activation/status'.format(device_host),
                            allow_redirects=False, verify=False)
    assert response.status_code == 200
    assert not json.loads(response.text)["data"]["activated"], response.text


def test_id_before_activation(device_host):
    response = requests.get('https://{0}/rest/id'.format(device_host), allow_redirects=False, verify=False)
    assert response.status_code == 200, response.text
    response_json = json.loads(response.text)
    assert 'data' in response_json
    assert 'success' in response_json
    assert 'mac_address' in response_json['data']
    assert 'title' in response_json['data']
    assert 'name' in response_json['data']


def test_activate_custom(device, device_host, main_domain):
    device.run_ssh('snap run platform.cli config set redirect.domain {}'.format(main_domain))
    device.run_ssh('snap run platform.cli config set redirect.api_url http://api.redirect')
    device.run_ssh('snap run platform.cli config set certbot.staging true')
    response = requests.post('https://{0}/rest/activate/custom'.format(device_host),
                             json={'domain': 'example.com',
                                   'device_username': 'user1',
                                   'device_password': DEFAULT_LOGS_SSH_PASSWORD}, verify=False)
    assert response.status_code == 200, response.text
    

def test_activate_premium(device, device_host, main_domain, redirect_user, redirect_password, arch):
    device.run_ssh('rm /var/snap/platform/current/platform.db')
    device.run_ssh('ls -la /var/snap/platform/current')
    device.run_ssh('snap run platform.cli config set redirect.domain {}'.format(main_domain))
    device.run_ssh('snap run platform.cli config set redirect.api_url http://api.redirect')
    device.run_ssh('snap run platform.cli config set certbot.staging true')
    response = requests.post('https://{0}/rest/activate/managed'.format(device_host),
                             json={'redirect_email': redirect_user,
                                   'redirect_password': redirect_password,
                                   'domain': '{}-syncloudexample.com'.format(arch),
                                   'device_username': 'user1',
                                   'device_password': DEFAULT_LOGS_SSH_PASSWORD}, verify=False)
    assert response.status_code == 200, response.text
    

def test_activate_device(device, device_host, main_domain, full_domain, redirect_user, redirect_password):
    device.run_ssh('rm /var/snap/platform/current/platform.db')
    device.run_ssh('ls -la /var/snap/platform/current')
    device.run_ssh('snap run platform.cli config set redirect.domain {}'.format(main_domain))
    device.run_ssh('snap run platform.cli config set redirect.api_url http://api.redirect')
    device.run_ssh('snap run platform.cli config set certbot.staging true')
    response = requests.post('https://{0}/rest/activate/managed'.format(device_host),
                             json={'redirect_email': redirect_user,
                                   'redirect_password': redirect_password,
                                   'domain': full_domain,
                                   'device_username': 'user1',
                                   'device_password': DEFAULT_LOGS_SSH_PASSWORD}, verify=False)
    assert response.status_code == 200, response.text


def test_reactivate_activated_device(device_host, full_domain, device_user, device_password,
                                     redirect_user, redirect_password):
    response = requests.post('https://{0}/rest/activate/managed'.format(device_host),
                             json={'redirect_email': redirect_user,
                                   'redirect_password': redirect_password,
                                   'domain': full_domain,
                                   'device_username': device_user,
                                   'device_password': device_password}, allow_redirects=False, verify=False)
    assert response.status_code == 502, response.text


def test_drop_activation(device, main_domain):
    device.run_ssh('rm /var/snap/platform/current/platform.db')
    device.run_ssh('ls -la /var/snap/platform/current')
    device.run_ssh('snap run platform.cli config set redirect.domain {}'.format(main_domain))
    device.run_ssh('snap run platform.cli config set redirect.api_url http://api.redirect')
    device.run_ssh('snap run platform.cli config set certbot.staging true')


def test_reactivate_good(device_host, full_domain, device_user, device_password,
                         redirect_user, redirect_password, device):
    response = requests.post('https://{0}/rest/activate/managed'.format(device_host),
                             json={'redirect_email': redirect_user,
                                   'redirect_password': redirect_password,
                                   'domain': full_domain,
                                   'device_username': device_user,
                                   'device_password': device_password}, verify=False)
    assert response.status_code == 200
    global LOGS_SSH_PASSWORD
    LOGS_SSH_PASSWORD = device_password
    device.ssh_password = device_password


def wait_for_activation(domain):
    def check():
        response = requests.get('https://{0}/rest/activation/status'.format(domain),
                                allow_redirects=False, verify=False)
        if response.status_code != 200:
            raise Exception()
        if not json.loads(response.text)["data"]:
            raise Exception()
    retry(check)


def test_deactivate(device, domain):
    wait_for_activation(domain)
    response = device.login_v2().post('https://{0}/rest/deactivate'.format(domain), verify=False,
                                   allow_redirects=False)
    assert '"success":true' in response.text
    assert response.status_code == 200


def test_activation_status_false_after_deactivate(device_host):
    response = requests.get('https://{0}/rest/activation/status'.format(device_host), allow_redirects=False,
                            verify=False)
    assert response.status_code == 200
    assert not json.loads(response.text)["data"]["activated"], response.text


def test_redirect_info(device_host, main_domain):
    response = requests.get('https://{0}/rest/redirect_info'.format(device_host), allow_redirects=False,
                            verify=False)
    assert response.status_code == 200
    assert json.loads(response.text)['data']["domain"] == main_domain, response.text


def test_reactivate_after_deactivate(device_host, full_domain, device_user, device_password,
                                     redirect_user, redirect_password, device):
    response = requests.post('https://{0}/rest/activate/managed'.format(device_host),
                             json={'redirect_email': redirect_user,
                                   'redirect_password': redirect_password,
                                   'domain': full_domain,
                                   'device_username': device_user,
                                   'device_password': device_password}, verify=False)
    assert response.status_code == 200
    global LOGS_SSH_PASSWORD
    LOGS_SSH_PASSWORD = device_password
    device.ssh_password = device_password


def test_activation_status_true(device_host):
    response = requests.get('https://{0}/rest/activation/status'.format(device_host), allow_redirects=False,
                            verify=False)
    assert response.status_code == 200
    assert json.loads(response.text)["data"]["activated"], response.text


def test_install_ca_cert(device_host, full_domain):
    run_ssh(device_host, 'cp /var/snap/platform/current/syncloud.ca.crt /usr/local/share/ca-certificates/syncloud.crt', password=LOGS_SSH_PASSWORD)
    run_ssh(device_host, 'update-ca-certificates', password=LOGS_SSH_PASSWORD)
    run_ssh(device_host, 'curl https://auth.{0}'.format(full_domain), password=LOGS_SSH_PASSWORD)


def test_install_testapp(device_host):
    local_install(device_host, LOGS_SSH_PASSWORD, join(DIR, 'testapp', 'testapp.snap'))


def test_install_streamapp(device_host):
    local_install(device_host, LOGS_SSH_PASSWORD, join(DIR, 'streamapp', 'streamapp.snap'))


def test_unauthorized(device_host):
    response = requests.get('https://{0}/rest/user'.format(device_host), allow_redirects=False, verify=False)
    assert response.status_code == 401


def test_uptime_unauthorized(device_host):
    response = requests.get('https://{0}/rest/uptime'.format(device_host), allow_redirects=False, verify=False)
    assert response.status_code == 401


def test_uptime(device, device_host):
    session = device.login_v2()
    response = session.get('https://{0}/rest/uptime'.format(device_host), verify=False)
    assert response.status_code == 200, response.text
    assert response.json()['data'] > 0, response.text


def test_storage_space(device, device_host):
    session = device.login_v2()
    response = session.get('https://{0}/rest/storage/space'.format(device_host), verify=False)
    assert response.status_code == 200, response.text
    space = response.json()['data']
    assert len(space['mounts']) > 0, response.text
    root = space['mounts'][0]
    assert root['path'] == '/', response.text
    assert root['kind'] == 'system', response.text
    assert root['total_kb'] > 0, response.text
    assert root['low'] == (root['free_kb'] < 2 * 1024 * 1024), response.text


def test_automatic_snapshots_are_disabled(device):
    def check():
        retention = device.run_ssh('snap get system snapshots.automatic.retention', throw=False)
        assert 'no' in retention, retention
    retry(check, retries=80)


def test_running_platform_web(device_host):
    print(check_output('nc -zv -w 1 {0} 443'.format(device_host), shell=True).decode())


def test_platform_rest(device_host):
    session = requests.session()
    session.mount('https://{0}'.format(device_host), HTTPAdapter(max_retries=5))
    response = session.get('https://{0}'.format(device_host), timeout=60, verify=False)
    assert response.status_code == 200


def test_index_is_revalidated(device_host):
    response = requests.get('https://{0}'.format(device_host), verify=False)
    assert response.status_code == 200
    assert response.headers['Cache-Control'] == 'no-cache'


def test_assets_are_immutable(device_host):
    index = requests.get('https://{0}'.format(device_host), verify=False)
    asset = re.search(r'/assets/[A-Za-z0-9._-]+\.js', index.text).group(0)
    response = requests.get('https://{0}{1}'.format(device_host, asset), verify=False)
    assert response.status_code == 200
    assert response.headers['Cache-Control'] == 'public, max-age=31536000, immutable'


def test_missing_asset_is_not_index(device_host):
    response = requests.get('https://{0}/assets/Missing.deadbeef.js'.format(device_host), verify=False)
    assert response.status_code == 404


def test_asset_content_type_is_javascript(device_host):
    index = requests.get('https://{0}'.format(device_host), verify=False)
    asset = re.search(r'/assets/[A-Za-z0-9._-]+\.js', index.text).group(0)
    response = requests.get('https://{0}{1}'.format(device_host, asset), verify=False)
    assert 'javascript' in response.headers['Content-Type']


def test_redirect_without_host_header_is_relative(device_host):
    context = ssl.create_default_context()
    context.check_hostname = False
    context.verify_mode = ssl.CERT_NONE
    with socket.create_connection((device_host, 443), timeout=10) as plain:
        with context.wrap_socket(plain) as tls:
            tls.sendall(b'GET /assets HTTP/1.0\r\n\r\n')
            response = b''
            while True:
                chunk = tls.recv(4096)
                if not chunk:
                    break
                response += chunk
    headers = response.decode().split('\r\n\r\n')[0].split('\r\n')
    assert headers[0].split(' ')[1] == '301', headers
    assert 'Location: /assets/' in headers, headers


def test_auth_index_is_revalidated(full_domain):
    response = requests.get('https://auth.{0}'.format(full_domain), verify=False)
    assert response.status_code == 200
    assert response.headers['Cache-Control'] == 'no-cache'


def test_auth_assets_are_immutable(full_domain):
    index = requests.get('https://auth.{0}'.format(full_domain), verify=False)
    asset = re.search(r'/assets/[A-Za-z0-9._-]+\.js', index.text).group(0)
    response = requests.get('https://auth.{0}{1}'.format(full_domain, asset), verify=False)
    assert response.status_code == 200
    assert response.headers['Cache-Control'] == 'public, max-age=31536000, immutable'


def test_auth_missing_asset_is_not_index(full_domain):
    response = requests.get('https://auth.{0}/assets/Missing.deadbeef.js'.format(full_domain), verify=False)
    assert response.status_code == 404


def test_api(device):
    time.sleep(10) # start-limit-hit
    device.scp_to_device(join(DIR, "api/api.test"), '/', throw=True)
    device.run_ssh('/api.test')


def test_oidc_discovery(full_domain):
    response = requests.get('https://auth.{0}/.well-known/openid-configuration'.format(full_domain), verify=False)
    assert response.status_code == 200, response.text
    config = response.json()
    assert 'authorization_endpoint' in config
    assert 'token_endpoint' in config


def test_oauth2_jwks(full_domain):
    discovery = requests.get('https://auth.{0}/.well-known/openid-configuration'.format(full_domain), verify=False).json()
    jwks_uri = discovery['jwks_uri']
    response = requests.get(jwks_uri, verify=False)
    assert response.status_code == 200, response.text
    jwks = response.json()
    assert 'keys' in jwks


def test_custom_proxy(device, device_host, full_domain):
    device.run_ssh('nohup /test/externalapp/externalapp > /tmp/syncloud/externalapp.log 2>&1 &', throw=False)
    time.sleep(2)
    add_host_alias("externalapp", device_host, full_domain)
    session = device.login_v2()
    response = session.post('https://{0}/rest/proxy_custom/add'.format(device_host),
                            json={'name': 'externalapp', 'host': 'localhost', 'port': 8585},
                            verify=False)
    assert response.status_code == 200, response.text
    assert json.loads(response.text)["success"], response.text

    response = session.get('https://{0}/rest/proxy_custom/list'.format(device_host), verify=False)
    assert response.status_code == 200, response.text
    proxies = json.loads(response.text)["data"]
    assert len(proxies) == 1
    assert proxies[0]["name"] == "externalapp"

    def check_proxy():
        response = requests.get('https://externalapp.{0}'.format(full_domain), verify=False)
        assert response.status_code == 200, response.text
        assert response.text == "external", response.text
    retry(check_proxy)

    response = session.post('https://{0}/rest/proxy_custom/remove'.format(device_host),
                            json={'name': 'externalapp'},
                            verify=False)
    assert response.status_code == 200, response.text


def test_custom_proxy_cli(device):
    device.run_ssh('snap run platform.cli proxy add --name cliproxy --host localhost --port 9090 --https')
    output = device.run_ssh('snap run platform.cli proxy list')
    proxies = json.loads(output)
    assert len(proxies) == 1
    assert proxies[0]["name"] == "cliproxy"
    assert proxies[0]["host"] == "localhost"
    assert proxies[0]["port"] == 9090
    assert proxies[0]["https"] is True

    device.run_ssh('snap run platform.cli proxy remove --name cliproxy')
    output = device.run_ssh('snap run platform.cli proxy list')
    proxies = json.loads(output)
    assert len(proxies) == 0


def test_testapp_access_change(device_host, full_domain):
    output = run_ssh(device_host, 'cat /var/snap/testapp/current/config/authelia-location.conf', password=LOGS_SSH_PASSWORD)
    assert 'unix:/var/snap/platform/current/authelia.socket:' in output, output


def test_testapp_access_change_hook(device_host):
    run_ssh(device_host, 'snap run testapp.access-change', password=LOGS_SSH_PASSWORD)


def test_testapp_session_unauthorized(full_domain):
    response = requests.get(
        'https://testapp.{0}/'.format(full_domain),
        verify=False,
        allow_redirects=False)
    assert response.status_code == 302, "expected redirect to login, got {0}".format(response.status_code)
    assert 'auth.{0}'.format(full_domain) in response.headers.get('Location', ''), response.headers.get('Location', '')


def test_testapp_session_authorized(full_domain, device_user, device_password):
    session = requests.session()
    session.post(
        'https://auth.{0}/api/firstfactor'.format(full_domain),
        json={'username': device_user, 'password': device_password},
        verify=False)
    response = session.get(
        'https://testapp.{0}/'.format(full_domain),
        verify=False,
        allow_redirects=False)
    assert response.status_code == 200, "expected 200 with session, got {0}: {1}".format(response.status_code, response.text)
    assert 'session protected page' in response.text, response.text


def test_testapp_receives_the_request_body_while_it_is_being_sent(full_domain):
    host = 'testapp.{0}'.format(full_domain)
    half = b'x' * 1048576
    context = ssl.create_default_context()
    context.check_hostname = False
    context.verify_mode = ssl.CERT_NONE
    with context.wrap_socket(socket.create_connection((host, 443)), server_hostname=host) as conn:
        conn.sendall('POST /upload HTTP/1.1\r\nHost: {0}\r\nContent-Length: {1}\r\n\r\n'.format(host, 2 * len(half)).encode())
        conn.sendall(half)
        received = 0
        deadline = time.time() + 30
        while received == 0 and time.time() < deadline:
            time.sleep(1)
            received = int(requests.get('https://{0}/upload/progress'.format(host), verify=False).text)
        assert received > 0, 'the app got none of the body before the client finished sending it'
        conn.sendall(half)
        response = b''
        while not response.endswith(str(2 * len(half)).encode()):
            data = conn.recv(4096)
            if not data:
                break
            response += data
    assert response.startswith(b'HTTP/1.1 200'), response


def test_testapp_basic_unauthorized(full_domain):
    response = requests.get(
        'https://testapp.{0}/basic'.format(full_domain),
        verify=False,
        allow_redirects=False)
    assert response.status_code == 401, "expected 401 without credentials, got {0}".format(response.status_code)


def test_testapp_basic_authorized(full_domain, device_user, device_password):
    response = requests.get(
        'https://{0}:{1}@testapp.{2}/basic'.format(device_user, device_password, full_domain),
        verify=False,
        allow_redirects=False)
    assert response.status_code == 200, "expected 200 with basic auth, got {0}: {1}".format(response.status_code, response.text)
    assert 'session protected page' in response.text, response.text


def stream_exchange(host, line):
    context = ssl.create_default_context()
    context.check_hostname = False
    context.verify_mode = ssl.CERT_NONE
    with socket.create_connection((host, 443), timeout=10) as raw:
        with context.wrap_socket(raw, server_hostname=host) as tls:
            tls.sendall(line.encode() + b'\n')
            reply = tls.makefile('r').readline().strip()
            return reply, tls.getsockname()[0]


def test_streamapp_gets_raw_tls_stream_with_client_address(full_domain):
    host = 'streamapp.{0}'.format(full_domain)
    for _ in range(30):
        try:
            reply, client = stream_exchange(host, 'not http at all')
            break
        except (OSError, ssl.SSLError):
            time.sleep(2)
    else:
        reply, client = stream_exchange(host, 'not http at all')
    assert reply == 'stream {0} not http at all'.format(client)


def test_remove_streamapp(device_host):
    run_ssh(device_host, 'snap remove streamapp', password=LOGS_SSH_PASSWORD)


def test_testapp_oidc_without_browser(full_domain, device_user, device_password):
    session = requests.session()
    response = session.post(
        'https://auth.{0}/api/firstfactor'.format(full_domain),
        json={'username': device_user, 'password': device_password},
        verify=False)
    assert response.status_code == 200, response.text
    response = session.get('https://testapp.{0}/oidc/login'.format(full_domain), verify=False)
    assert response.status_code == 200, "{0}: {1}".format(response.status_code, response.text)
    assert response.text.startswith('OK {0} email='.format(device_user)), response.text
    assert response.text.endswith('groups=syncloud'), response.text


def wait_for_testapp_issuer(full_domain, issuer):
    for attempt in range(60):
        response = requests.get('https://testapp.{0}/oidc/discovery'.format(full_domain), verify=False)
        if response.status_code == 200 and response.text == 'OK {0}'.format(issuer):
            return
        print('discovery attempt {0}/60: {1} {2}'.format(attempt + 1, response.status_code, response.text))
        time.sleep(2)
    assert False, 'testapp never discovered issuer {0}: {1} {2}'.format(issuer, response.status_code, response.text)


def test_testapp_oidc_discovery_over_socket(full_domain):
    wait_for_testapp_issuer(full_domain, 'https://auth.{0}'.format(full_domain))


def set_default_app(device, device_host, app):
    return device.login_v2().post('https://{0}/rest/default_app'.format(device_host), json={'app': app}, verify=False)


def test_www_without_default_app(full_domain):
    response = requests.get('https://www.{0}/'.format(full_domain), verify=False, allow_redirects=False)
    assert response.status_code == 502, response.text


def test_default_app_must_be_installed(device, device_host):
    response = set_default_app(device, device_host, 'notinstalled')
    assert response.status_code == 400, response.text
    assert 'notinstalled is not installed' in response.text, response.text


def test_default_app_set(device, device_host):
    response = set_default_app(device, device_host, 'testapp')
    assert response.status_code == 200, response.text
    response = device.login_v2().get('https://{0}/rest/default_app'.format(device_host), verify=False)
    assert json.loads(response.text)['data']['app'] == 'testapp', response.text


def test_default_app_serves_www(full_domain):
    response = requests.get('https://www.{0}/'.format(full_domain), verify=False, allow_redirects=False)
    assert response.status_code == 302, response.text
    assert 'auth.{0}'.format(full_domain) in response.headers.get('Location', ''), response.headers.get('Location', '')


def test_default_app_oidc_login_on_www(full_domain, device_user, device_password):
    session = requests.session()
    response = session.post(
        'https://auth.{0}/api/firstfactor'.format(full_domain),
        json={'username': device_user, 'password': device_password},
        verify=False)
    assert response.status_code == 200, response.text
    response = session.get('https://www.{0}/oidc/login'.format(full_domain), verify=False)
    assert response.status_code == 200, "{0}: {1}".format(response.status_code, response.text)
    assert response.url.startswith('https://www.{0}/oidc/callback?'.format(full_domain)), response.url
    assert response.text.startswith('OK {0} email='.format(device_user)), response.text


def test_default_app_unset(device, device_host, full_domain):
    response = set_default_app(device, device_host, '')
    assert response.status_code == 200, response.text
    response = requests.get('https://www.{0}/'.format(full_domain), verify=False, allow_redirects=False)
    assert response.status_code == 502, response.text


def test_get_access(device, domain):
    response = device.login_v2().get('https://{0}/rest/access'.format(domain), verify=False)
    print(response.text)
    assert json.loads(response.text)["success"]
    assert json.loads(response.text)["data"]["ipv4_enabled"]
    assert response.status_code == 200


def test_installer_status(device, device_host):
    session = device.login_v2()
    for attempt in range(90):
        response = session.get('https://{0}/rest/installer/status'.format(device_host), allow_redirects=False, verify=False)
        assert response.status_code == 200
        if not json.loads(response.text)["data"]["is_running"]:
            return
        print('installer still running (attempt {0}/90): {1}'.format(attempt + 1, response.text))
        time.sleep(2)
    assert False, 'installer still running after 180s: {0}'.format(response.text)


def test_network_interfaces(device, domain):
    response = device.login_v2().get('https://{0}/rest/network/interfaces'.format(domain), verify=False)
    print(response.text)
    assert json.loads(response.text)["success"]
    assert response.status_code == 200


def test_send_logs(device, domain):
    response = device.login_v2().post('https://{0}/rest/logs/send?include_support=false'.format(domain), verify=False)
    print(response.text)
    assert json.loads(response.text)["success"]
    assert response.status_code == 200


def test_proxy_image(device, domain):
    response = device.login_v2().get('https://{0}/rest/proxy/image?channel=stable&app=files'.format(domain), verify=False)
    assert response.status_code == 200


def test_available_apps(device, domain, artifact_dir):
    response = device.login_v2().get('https://{0}/rest/apps/available'.format(domain), verify=False)
    with open('{0}/rest.available_apps.json'.format(artifact_dir), 'w') as the_file:
        the_file.write(response.text)
    assert response.status_code == 200
    assert len(json.loads(response.text)['data']) > 0


def test_device_url(device, domain, artifact_dir, full_domain):
    response = device.login_v2().get('https://{0}/rest/device/url'.format(domain), verify=False)
    with open('{0}/rest.device.url.json'.format(artifact_dir), 'w') as the_file:
        the_file.write(response.text)
    assert json.loads(response.text)["success"]
    assert response.status_code == 200
    assert json.loads(response.text)["data"] == 'https://{}'.format(full_domain), response.text


def test_api_url_443(device, domain):
    response = device.login_v2().get('https://{0}/rest/access'.format(domain), verify=False)
    assert response.status_code == 200

    response = device.login_v2().post('https://{0}/rest/access'.format(domain), verify=False,
                                   json={'ipv4_enabled': False,
                                         'ipv4_public': False,
                                         'access_port': 443})
    assert json.loads(response.text)["success"]
    assert response.status_code == 200

    response = device.login_v2().get('https://{0}/rest/access'.format(domain), verify=False)
    assert response.status_code == 200


def test_api_access_port_0(device, domain, full_domain):
    try:
        response = device.login_v2().post('https://{0}/rest/access'.format(domain), verify=False,
                                       json={'ipv4_enabled': True,
                                             'ipv4_public': False,
                                             'access_port': 0})
        assert not json.loads(response.text)["success"], response.text
        response = device.login_v2().get('https://{0}/rest/device/url'.format(domain), verify=False)
        assert json.loads(response.text)["data"] == 'https://{}'.format(full_domain), response.text
    finally:
        device.login_v2().post('https://{0}/rest/access'.format(domain), verify=False,
                            json={'ipv4_enabled': False,
                                  'ipv4_public': False,
                                  'access_port': 443})


def test_api_url_10000(device, domain, full_domain):
    response = device.login_v2().post('https://{0}/rest/access'.format(domain), verify=False,
                                   json={'ipv4_enabled': False,
                                         'ipv4_public': False,
                                         'access_port': 10000})
    assert json.loads(response.text)["success"]
    assert response.status_code == 200
    wait_for_testapp_issuer(full_domain, 'https://auth.{0}:10000'.format(full_domain))

    response = device.login_v2().get('https://{0}/rest/access'.format(domain), verify=False)
    assert response.status_code == 200

    response = device.login_v2().post('https://{0}/rest/access'.format(domain), verify=False,
                                   json={'ipv4_enabled': False,
                                         'ipv4_public': False,
                                         'access_port': 443})
    assert json.loads(response.text)["success"]
    wait_for_testapp_issuer(full_domain, 'https://auth.{0}'.format(full_domain))


def test_cron(device):
    device.run_ssh('snap run platform.cli cron')


def test_rest_installed_apps(device, domain, artifact_dir):
    response = device.login_v2().get('https://{0}/rest/apps/installed'.format(domain), verify=False)
    assert response.status_code == 200
    with open('{0}/rest.installed_apps.json'.format(artifact_dir), 'w') as the_file:
        the_file.write(response.text)
    assert response.status_code == 200
    assert len(json.loads(response.text)['data']) == 1


def test_rest_not_installed_app(device, domain, artifact_dir):
    response = device.login_v2().get('https://{0}/rest/app?app_id=files'.format(domain), verify=False)
    assert response.status_code == 200
    with open('{0}/rest.app.not.installed.json'.format(artifact_dir), 'w') as the_file:
        the_file.write(response.text)
    assert response.status_code == 200


def test_rest_platform_version(device, domain, artifact_dir):
    response = device.login_v2().get('https://{0}/rest/app?app_id=platform'.format(domain), verify=False)
    assert response.status_code == 200
    with open('{0}/rest.platform.version.json'.format(artifact_dir), 'w') as the_file:
        the_file.write(response.text)
    assert response.status_code == 200



def wait_for_jobs(domain, session):
    wait_for_response(session, 'https://{0}/rest/job/status'.format(domain),
                      lambda r: json.loads(r.text)['data']['status'] == 'Idle',
                      attempts=100)


def test_backup_rest(device, artifact_dir, domain):
    session = device.login_v2()
    response = session.post('https://{0}/rest/backup/create'.format(domain), json={'app': 'testapp'}, verify=False)
    assert response.status_code == 200
    assert json.loads(response.text)['success']

    wait_for_jobs(domain, session)

    response = device.http_get('/rest/backup/list')
    assert response.status_code == 200
    open('{0}/rest.backup.list.json'.format(artifact_dir), 'w').write(response.text)
    print(response.text)
    backup = json.loads(response.text)['data'][0]
    assert_backup_complete(device, backup)

    response = session.post(
        'https://{0}/rest/backup/restore'.format(domain),
        json={'app': 'testapp', 'file': '{0}'.format(backup['file'])},
        verify=False)
    assert response.status_code == 200

    wait_for_jobs(domain, session)
    assert_links_restored(device)


def test_backup_cli(device, artifact_dir):
    device.run_ssh("snap run platform.cli backup create testapp")
    response = device.run_ssh("snap run platform.cli backup list")
    open('{0}/cli.backup.list.json'.format(artifact_dir), 'w').write(response)
    print(response)
    backup = json.loads(response)[0]
    assert_backup_complete(device, backup)
    device.run_ssh("snap run platform.cli backup restore {0}".format(backup['file']))
    assert_links_restored(device)


def assert_backup_complete(device, backup):
    listing = device.run_ssh('tar tvf {0}/{1}'.format(backup['path'], backup['file']))
    assert './current/config/' in listing
    assert './common/testapp/snap/testapp/current -> ' in listing
    assert './common/dangling -> missing' in listing


def assert_links_restored(device):
    revision = device.run_ssh('readlink /var/snap/testapp/current').strip()
    assert device.run_ssh('readlink /var/snap/testapp/common/testapp/snap/testapp/current').strip() == revision
    assert device.run_ssh('readlink /var/snap/testapp/common/dangling').strip() == 'missing'


def test_rest_backup_list(device, domain, artifact_dir):
    response = device.login_v2().get('https://{0}/rest/backup/list'.format(domain), verify=False)
    assert response.status_code == 200
    with open('{0}/rest.backup.list.json'.format(artifact_dir), 'w') as the_file:
        the_file.write(response.text)
    assert json.loads(response.text)['success']


@pytest.fixture(scope='function')
def loop_device(device_host):
    yield from attached_loop_device(device_host, '/tmp/disk')


@pytest.fixture(scope='function')
def second_loop_device(device_host):
    yield from attached_loop_device(device_host, '/var/tmp/disk2')


def attached_loop_device(device_host, dev_file):
    loop_device_cleanup(device_host, dev_file, password=LOGS_SSH_PASSWORD)

    print('adding loop device')
    run_ssh(device_host, 'dd if=/dev/zero bs=20M count=10 conv=fsync of={0}'.format(dev_file), password=LOGS_SSH_PASSWORD)
    run_ssh(device_host, 'ls -la {0}'.format(dev_file), password=LOGS_SSH_PASSWORD)
    loop = run_ssh(device_host, 'losetup -fP --show {0}'.format(dev_file), password=LOGS_SSH_PASSWORD)
    run_ssh(device_host, 'losetup', password=LOGS_SSH_PASSWORD)
    run_ssh(device_host, 'losetup -j {0} | grep {0}'.format(dev_file), password=LOGS_SSH_PASSWORD, retries=3)
    run_ssh(device_host, 'sync', password=LOGS_SSH_PASSWORD)
    run_ssh(device_host, 'partprobe {0}'.format(loop), password=LOGS_SSH_PASSWORD, retries=3)
    yield loop

    loop_device_cleanup(device_host, dev_file, password=LOGS_SSH_PASSWORD)


def disk_writable(domain):
    run_ssh(domain, 'ls -la /data/', password=LOGS_SSH_PASSWORD)
    run_ssh(domain, "touch /data/test.file", password=LOGS_SSH_PASSWORD)

mkfs = {
  'btrfs': '/snap/platform/current/btrfs/bin/mkfs.sh -O ^block-group-tree',
  'ext4': 'mkfs.ext4'
}
@pytest.mark.parametrize("fs_type", ['ext4', 'btrfs'])
def test_public_settings_disk_add_remove(loop_device, device, fs_type, domain, artifact_dir):
    disk_create(loop_device, fs_type, device)
    assert disk_activate(loop_device, device, domain, artifact_dir) == '/opt/disk/external/platform'
    disk_writable(domain)
    assert disk_deactivate(loop_device, device, domain) == '/opt/disk/internal/platform'


def test_storage_array_health_and_checks(loop_device, device, domain, artifact_dir):
    device.run_ssh('/snap/platform/current/smartmontools/bin/smartctl.sh --version')
    assert disk_activate(loop_device, device, domain, artifact_dir) == '/opt/disk/external/platform'
    session = device.login_v2()
    url = 'https://{0}/rest/storage/{1}'.format

    disks = session.get(url(domain, 'disks'), verify=False).json()['data']
    disk = next(d for d in disks if d['device'] == loop_device)
    assert disk['devid'] == '1', disk
    assert disk['errors'] == {'write': 0, 'read': 0, 'flush': 0, 'corruption': 0, 'generation': 0}, disk
    assert not disk['has_errors'], disk
    assert disk['raid'] != '' and disk['raid_metadata'] != '', disk

    response = session.post(url(domain, 'errors/reset'), verify=False)
    assert response.status_code == 200, response.text
    health = storage_health(session, domain, artifact_dir, 'before')
    loop_health = next(d for d in health['disks'] if d['device'] == loop_device)
    assert not loop_health['smart']['available'], loop_health
    assert loop_health['link'] == {'count': 0}, loop_health
    assert loop_health['io'] == {'count': 0}, loop_health
    assert health['scrub']['state'] == 'never', health

    device.run_ssh('dd if=/dev/urandom of=/opt/disk/external/scrub.data bs=1M count=20 conv=fsync')
    response = session.post(url(domain, 'check'), verify=False)
    assert response.status_code == 200, response.text
    wait_for_response(session, url(domain, 'health'),
                      lambda r: r.json()['data']['scrub']['state'] == 'finished',
                      attempts=60)
    health = storage_health(session, domain, artifact_dir, 'after.scrub')
    assert 'errors' not in health['scrub'], health
    assert health['scrub']['uncorrectable'] == 0, health
    loop_health = next(d for d in health['disks'] if d['device'] == loop_device)
    assert loop_health['io'] == {'count': 0}, loop_health
    device.run_ssh('rm /opt/disk/external/scrub.data')

    response = session.post(url(domain, 'errors/reset'), verify=False)
    assert response.status_code == 200, response.text

    response = session.get(url(domain, 'alerts'), verify=False)
    assert response.status_code == 200, response.text
    problems = response.json()['data']['problems']
    assert [p for p in problems if p.get('device', '') in ('', loop_device)] == [], response.text
    response = session.post(url(domain, 'alerts/seen'), verify=False)
    assert response.status_code == 200, response.text
    response = session.get(url(domain, 'alerts'), verify=False)
    assert not response.json()['data']['new'], response.text

    response = session.post(url(domain, 'check/smart'), json={'device': loop_device}, verify=False)
    assert response.status_code == 500, response.text
    assert 'Unable to detect device type' in response.json()['message'], response.text

    response = session.post(url(domain, 'check/smart'), json={'device': '/dev/notadisk'}, verify=False)
    assert response.status_code == 500, response.text
    assert response.json()['message'] == 'unknown disk: /dev/notadisk', response.text

    response = session.post(url(domain, 'check/schedule'), json={'enabled': True}, verify=False)
    assert response.status_code == 200, response.text
    assert session.get(url(domain, 'check/schedule'), verify=False).json()['data'] == {'enabled': True}
    response = session.post(url(domain, 'check/schedule'), json={'enabled': False}, verify=False)
    assert response.json()['data'] == {'enabled': False}, response.text

    assert disk_deactivate(loop_device, device, domain) == '/opt/disk/internal/platform'
    response = session.post(url(domain, 'errors/reset'), verify=False)
    assert response.status_code == 500, response.text
    assert response.json()['message'] == 'no active btrfs disk array', response.text
    assert storage_health(session, domain, artifact_dir, 'deactivated')['scrub'] is None


def test_storage_scrub_repairs_a_damaged_copy(loop_device, second_loop_device, device, domain, artifact_dir):
    loops = [loop_device, second_loop_device]
    assert disks_activate(loops, device, domain, artifact_dir) == '/opt/disk/external/platform'
    device.run_ssh('yes SYNCLOUD-SCRUB-REPAIR | head -c 1048576 > /opt/disk/external/scrub.repair && sync')
    device.run_ssh('blockdev --flushbufs {0} {1}'.format(*loops))
    offset = device.run_ssh("grep -obUaF SYNCLOUD-SCRUB-REPAIR {0} | head -1 | cut -d: -f1".format(loop_device))
    device.run_ssh('dd if=/dev/zero of={0} bs=4096 count=1 seek={1} oflag=seek_bytes conv=notrunc,fsync'.format(loop_device, offset.strip()))
    device.run_ssh('blockdev --flushbufs {0}'.format(loop_device))

    session = device.login_v2()
    url = 'https://{0}/rest/storage/{1}'.format
    response = session.post(url(domain, 'check'), verify=False)
    assert response.status_code == 200, response.text
    wait_for_response(session, url(domain, 'health'),
                      lambda r: r.json()['data']['scrub']['state'] == 'finished',
                      attempts=60)
    health = storage_health(session, domain, artifact_dir, 'scrub.repair')
    assert 'errors' in health['scrub'], health
    assert health['scrub']['corrected'] > 0, health
    assert health['scrub']['uncorrectable'] == 0, health

    response = session.post(url(domain, 'check'), verify=False)
    assert response.status_code == 200, response.text
    wait_for_response(session, url(domain, 'health'),
                      lambda r: r.json()['data']['scrub']['state'] == 'finished'
                      and 'errors' not in r.json()['data']['scrub'],
                      attempts=60)
    health = storage_health(session, domain, artifact_dir, 'scrub.repaired')
    assert 'errors' not in health['scrub'], health

    device.run_ssh('rm /opt/disk/external/scrub.repair')
    response = session.post(url(domain, 'errors/reset'), verify=False)
    assert response.status_code == 200, response.text
    problems = session.get(url(domain, 'alerts'), verify=False).json()['data']['problems']
    assert [p for p in problems if p.get('device', '') in loops] == [], problems
    assert disk_deactivate(loop_device, device, domain) == '/opt/disk/internal/platform'


def test_storage_add_disk_to_active_array_keeps_data_linked(loop_device, second_loop_device, device, domain, artifact_dir):
    loops = [loop_device, second_loop_device]
    assert disk_activate(loop_device, device, domain, artifact_dir) == '/opt/disk/external/platform'
    device.run_ssh('echo kept > /opt/disk/external/add.marker')
    link = device.run_ssh('stat -c %i /data')
    session = disks_activate_existing(loops, device, domain)
    assert device.run_ssh('stat -c %i /data') == link
    assert device.run_ssh('cat /opt/disk/external/add.marker') == 'kept'
    assert_one_raid1_array(loops, session, device, domain)
    device.run_ssh('rm /opt/disk/external/add.marker')
    assert disk_deactivate(loop_device, device, domain) == '/opt/disk/internal/platform'


def test_storage_activate_array_with_a_new_disk_adds_it(loop_device, second_loop_device, device, domain, artifact_dir):
    loops = [loop_device, second_loop_device]
    assert disk_activate(loop_device, device, domain, artifact_dir) == '/opt/disk/external/platform'
    device.run_ssh('echo kept > /opt/disk/external/add.marker')
    assert disk_deactivate(loop_device, device, domain) == '/opt/disk/internal/platform'
    session = disks_activate_existing(loops, device, domain)
    assert current_disk_link(device) == '/opt/disk/external/platform'
    assert device.run_ssh('cat /opt/disk/external/add.marker') == 'kept'
    assert_one_raid1_array(loops, session, device, domain)
    device.run_ssh('rm /opt/disk/external/add.marker')
    assert disk_deactivate(loop_device, device, domain) == '/opt/disk/internal/platform'


def test_storage_refuses_disks_of_different_filesystems(loop_device, second_loop_device, device, domain):
    for loop in [loop_device, second_loop_device]:
        device.run_ssh('/snap/platform/current/btrfs/bin/mkfs.sh -f -K -O ^block-group-tree {0}'.format(loop))
    device.run_ssh('udevadm settle')
    session = device.login_v2()
    response = session.post('https://{0}/rest/storage/activate/disk'.format(domain), verify=False,
                            json={'devices': [loop_device, second_loop_device], 'format': False})
    assert response.status_code == 200, response.text
    wait_for_jobs(domain, session)
    response = session.get('https://{0}/rest/storage/error/last'.format(domain), verify=False)
    assert 'different filesystems' in response.text, response.text
    session.post('https://{0}/rest/storage/error/clear'.format(domain), verify=False)
    assert current_disk_link(device) == '/opt/disk/internal/platform'


def test_storage_rebuild_from_one_disk_leaves_a_damaged_folder_behind(loop_device, second_loop_device, device, domain, artifact_dir):
    loops = [loop_device, second_loop_device]
    device.run_ssh('mount --make-rshared /')
    assert disks_activate(loops, device, domain, artifact_dir) == '/opt/disk/external/platform'
    device.run_ssh('mkdir /opt/disk/external/kept /opt/disk/external/damaged')
    device.run_ssh('head -c 4194304 /dev/urandom > /opt/disk/external/kept/file')
    kept = device.run_ssh('sha256sum /opt/disk/external/kept/file').split()[0]
    device.run_ssh('yes SYNCLOUD-REBUILD-DAMAGED | head -c 1048576 > /opt/disk/external/damaged/file && sync')
    for loop in loops:
        device.run_ssh('blockdev --flushbufs {0}'.format(loop))
        offset = device.run_ssh("grep -obUaF SYNCLOUD-REBUILD-DAMAGED {0} | head -1 | cut -d: -f1".format(loop))
        device.run_ssh('dd if=/dev/zero of={0} bs=4096 count=1 seek={1} oflag=seek_bytes conv=notrunc,fsync'.format(loop, offset.strip()))
        device.run_ssh('blockdev --flushbufs {0}'.format(loop))

    output = device.run_ssh('/snap/platform/current/bin/storage-rebuild-from-disk.sh --keep {0} --wipe {1} --exclude damaged'.format(*loops), throw=False)
    with open('{0}/storage-rebuild.log'.format(artifact_dir), 'w') as the_file:
        the_file.write(output)
    assert 'storage rebuild finished' in output, output

    assert current_disk_link(device) == '/opt/disk/external/platform'
    assert device.run_ssh('sha256sum /opt/disk/external/kept/file').split()[0] == kept
    assert 'damaged' not in device.run_ssh('ls /opt/disk/external').split()
    assert_one_raid1_array(loops, device.login_v2(), device, domain)
    device.run_ssh('rm -r /opt/disk/external/kept')
    assert disk_deactivate(loop_device, device, domain) == '/opt/disk/internal/platform'


def disks_activate_existing(loops, device, domain):
    session = device.login_v2()
    response = session.post('https://{0}/rest/storage/activate/disk'.format(domain), verify=False,
                            json={'devices': loops, 'format': False})
    assert response.status_code == 200, response.text
    wait_for_jobs(domain, session)
    response = session.get('https://{0}/rest/storage/error/last'.format(domain), verify=False)
    assert response.status_code == 200, response.text
    return session


def assert_one_raid1_array(loops, session, device, domain):
    response = session.get('https://{0}/rest/storage/disks'.format(domain), verify=False)
    disks = [d for d in response.json()['data'] if d['device'] in loops]
    assert [d['active'] for d in disks] == [True, True], response.text
    assert len(set(d['uuid'] for d in disks)) == 1, response.text
    df = device.run_ssh('/snap/platform/current/btrfs/bin/btrfs.sh filesystem df /opt/disk/external')
    assert 'Data, RAID1' in df, df
    assert 'Metadata, RAID1' in df, df


def storage_health(session, domain, artifact_dir, name):
    response = session.get('https://{0}/rest/storage/health'.format(domain), verify=False)
    with open('{0}/rest.storage.health.{1}.json'.format(artifact_dir, name), 'w') as the_file:
        the_file.write(response.text)
    assert response.status_code == 200, response.text
    return response.json()['data']


def test_public_settings_partition_add_remove(loop_device, device, domain, artifact_dir):
    device.run_ssh('/snap/platform/current/bin/disk_format.sh {0}'.format(loop_device), retries=3)
    partition = device.run_ssh('lsblk -pl -o NAME,TYPE {0} | grep part | head -1'.format(loop_device)).split()[0]
    session = device.login_v2()
    response = session.post('https://{0}/rest/storage/activate/partition'.format(domain), verify=False,
                            json={'device': partition, 'format': False})
    assert response.status_code == 200, response.text
    wait_for_jobs(domain, session)
    assert current_disk_link(device) == '/opt/disk/external/platform'
    disk_writable(domain)
    assert disk_deactivate(loop_device, device, domain) == '/opt/disk/internal/platform'


def disk_create(loop, fs, device):
    tmp_disk = '/tmp/test'
    device.run_ssh('{0} {1}'.format(mkfs[fs], loop), retries=3)

    device.run_ssh('rm -rf {0}'.format(tmp_disk))
    device.run_ssh('mkdir {0}'.format(tmp_disk))
    device.run_ssh('sync')

    device.run_ssh('mount {0} {1}'.format(loop, tmp_disk), retries=3)
    for mount in device.run_ssh('mount', debug=True).splitlines():
        if 'loop' in mount:
            print(mount)
    device.run_ssh('umount {0}'.format(loop))


def disk_activate(loop, device, domain, artifact_dir):
    return disks_activate([loop], device, domain, artifact_dir)


def disks_activate(loops, device, domain, artifact_dir):
    session = device.login_v2()
    response = session.get('https://{0}/rest/storage/disks'.format(domain))
    print(response.text)
    with open('{0}/rest.storage.disks.json'.format(artifact_dir), 'w') as the_file:
        the_file.write(response.text)

    for loop in loops:
        assert loop in response.text
    assert response.status_code == 200

    response = session.post('https://{0}/rest/storage/activate/disk'.format(domain), verify=False,
                            json={'devices': loops, 'format': True})
    assert response.status_code == 200, response.text
    wait_for_jobs(domain, session)

    return current_disk_link(device)


def disk_deactivate(loop, device, domain):
    response = device.login_v2().post('https://{0}/rest/storage/deactivate'.format(domain), verify=False,
                                   json={'device': loop})
    assert response.status_code == 200
    return current_disk_link(device)


def current_disk_link(device):
    return device.run_ssh("realpath /data/platform")


def test_if_cron_is_empty_after_install(device_host):
    cron_is_empty_after_install(device_host)


def cron_is_empty_after_install(device_host):
    crontab = run_ssh(device_host, "crontab -l", password=LOGS_SSH_PASSWORD, throw=False)
    assert 'no crontab for root' in crontab, crontab


def test_installer_version(domain, device, artifact_dir):
    response = device.login_v2().get('https://{0}/rest/installer/version'.format(domain), allow_redirects=False,
                                  verify=False)
    with open('{0}/rest.installer.version.json'.format(artifact_dir), 'w') as the_file:
        the_file.write(response.text)

    assert response.status_code == 200, response.text


def test_system_upgrade_finishes_a_saved_plan(domain, device):
    plan = '/var/snap/platform/current/system-upgrade.json'
    device.run_ssh("echo '{{}}' > {0}".format(plan))
    session = device.login_v2()
    wait_for_response(session, 'https://{0}/rest/upgrade'.format(domain),
                      lambda r: r.json()['data']['running'] is False,
                      attempts=30)
    device.run_ssh('test ! -e {0}'.format(plan))


def test_local_upgrade(app_archive_path, device_host):
    local_install(device_host, LOGS_SSH_PASSWORD, app_archive_path)


def test_reinstall_local_after_upgrade(app_archive_path, device_host):
    local_install(device_host, LOGS_SSH_PASSWORD, app_archive_path)


def test_https_performance(device_host):
    print(check_output('ab -c 1 -n 1000 https://{0}/ping'.format(device_host), shell=True).decode())


def test_cli_ipv4(device):
    ipv4 = device.run_ssh('snap run platform.cli ipv4'.format(TMP_DIR), throw=False)
    assert re.search(r"^\d*?\.\d*?\.\d*?\.\d*?$", ipv4) is not None


def test_https_backend_performance(device_host):
    print(check_output('ab -c 1 -n 1000 https://{0}/rest/id'.format(device_host), shell=True).decode())


def test_cli_user_add_remove(device):
    device.run_ssh('snap run platform.cli user add testuser --password=testpassword123')
    device.run_ssh('snap run platform.cli user remove testuser')


def test_login_second_factor_requires_session_and_refuses_overwrite(device, full_domain):
    user = 'sec2fa'
    auth = 'https://auth.{0}'.format(full_domain)
    device.run_ssh('snap run platform.cli user add {0} --password=Password1'.format(user))
    try:
        anonymous = requests.post('{0}/login/totp/setup'.format(auth), verify=False)
        assert anonymous.status_code == 401, anonymous.text

        session = requests.Session()
        first = session.post('{0}/api/firstfactor'.format(auth),
                             json={'username': user, 'password': 'Password1', 'keepMeLoggedIn': False}, verify=False)
        assert first.status_code == 200, first.text

        setup = session.post('{0}/login/totp/setup'.format(auth), verify=False)
        assert setup.status_code == 200, setup.text

        overwrite = session.post('{0}/login/totp/setup'.format(auth), verify=False)
        assert overwrite.status_code == 403, overwrite.text

        session.post('{0}/api/user/session/elevation'.format(auth), verify=False)
        elevation = session.post('{0}/login/passkey/elevation'.format(auth), verify=False)
        assert elevation.status_code == 403, elevation.text
    finally:
        device.run_ssh('snap run platform.cli reset-totp {0}'.format(user), throw=False)
        device.run_ssh('snap run platform.cli user remove {0}'.format(user), throw=False)


def test_cli_cert_fake(device, device_host):
    cert_path = '/var/snap/platform/current/syncloud.crt'
    ca_path = '/var/snap/platform/current/syncloud.ca.crt'
    cert_serial_before = device.run_ssh('cat {} | openssl x509 -noout -serial'.format(cert_path)).strip()
    ca_serial_before = device.run_ssh('cat {} | openssl x509 -noout -serial'.format(ca_path)).strip()
    device.run_ssh('snap run platform.cli cert --fake')
    cert_serial_after = device.run_ssh('cat {} | openssl x509 -noout -serial'.format(cert_path)).strip()
    ca_serial_after = device.run_ssh('cat {} | openssl x509 -noout -serial'.format(ca_path)).strip()
    assert cert_serial_before != cert_serial_after, 'cert was not regenerated: {}'.format(cert_serial_after)
    assert ca_serial_before != ca_serial_after, 'CA was not regenerated: {}'.format(ca_serial_after)
    device.run_ssh('openssl verify -CAfile {} {}'.format(ca_path, cert_path))
    cert_file = device.run_ssh('cat {}'.format(cert_path))
    for _ in range(30):
        served = ssl.get_server_certificate((device_host, 443))
        if served.strip() in cert_file:
            return
        time.sleep(2)
    assert served.strip() in cert_file, '443 still serves the old certificate after cert --fake'


def test_admin_api_secured(device, domain):
    # Unauthenticated requests to admin endpoints should return 401
    admin_endpoints = [
        '/rest/2fa',
        '/rest/backup/list',
        '/rest/storage/disks',
        '/rest/certificate',
        '/rest/access',
        '/rest/apps/available',
    ]
    for endpoint in admin_endpoints:
        response = requests.get('https://{0}{1}'.format(domain, endpoint), verify=False, allow_redirects=False)
        assert response.status_code == 401, 'Expected 401 for {}, got {}'.format(endpoint, response.status_code)


def test_non_admin_api_allowed(device, domain):
    # Non-admin accessible endpoints should return 401 when unauthenticated (not 403)
    user_endpoints = [
        '/rest/apps/installed',
    ]
    for endpoint in user_endpoints:
        response = requests.get('https://{0}{1}'.format(domain, endpoint), verify=False, allow_redirects=False)
        assert response.status_code == 401, 'Expected 401 for {}, got {}'.format(endpoint, response.status_code)


def retry(method, retries=10):
    attempt = 0
    exception = None
    while attempt < retries:
        try:
            return method()
        except Exception as e:
            exception = e
            print('error (attempt {0}/{1}): {2}'.format(attempt + 1, retries, str(e)))
            time.sleep(5)
        attempt += 1
    raise exception

def wait_for_installer(web_session, host, attempts=60):
    is_running = True
    attempt = 0
    while is_running and attempt < attempts:
        try:
            response = web_session.get('https://{0}/rest/installer/status'.format(host), verify=False)
            if response.status_code == 200:
                status = json.loads(response.text)
                is_running = status['data']['is_running']
        except Exception as e:
            print(str(e))

        print("attempt: {0}/{1}".format(attempt, attempts))
        attempt += 1
        time.sleep(10)

    if is_running:
        raise Exception("time out waiting for thr installer")
