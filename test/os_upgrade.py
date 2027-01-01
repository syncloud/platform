import hashlib
import json
import os
import time
import urllib.request
from datetime import datetime
from os.path import dirname, join
from subprocess import run

import pytest
from syncloudlib.integration.installer import local_install

DIR = dirname(__file__)
TMP_DIR = '/tmp/syncloud'
DEVICE_PASSWORD = 'syncloud'
UPGRADE_TIMEOUT = 60 * 60
SSH_RETRIES = 4
SSH_WINDOW_SECONDS = 30
OLD_KEYRING = 'debian-archive-keyring_2019.1_all.deb'
OLD_KEYRING_URL = 'https://snapshot.debian.org/file/725544d25979021dc1fb8b7e05e0119f47e77eda/' + OLD_KEYRING
OLD_KEYRING_SHA256 = '9cefd8917f3d97a999c136aa87f04a3024408b5bc1de470de7d6dfa5e4bd4361'
CUT_OFF_SSH_SERVER = '1:8.4p1-5+deb11u1'
BULLSEYE_SSH_SERVER = '1:8.4p1-5+deb11u3'
BUSTER_SSH = '1:7.9p1-'
BULLSEYE_KEYRING = '2021.1.1'
BULLSEYE_RUNIT_HELPER = '2.10.3'
RUNIT_HELPER = '/lib/runit-helper/runit-helper'
FOREIGN_LSB_BASE = '11.1.0+rpt2'
LSB_INIT_FUNCTIONS = '/lib/lsb/init-functions'
BUSTER_SOURCES = ['deb http://archive.debian.org/debian buster main', 'deb http://archive.debian.org/debian-security buster/updates main']
CUT_OFF_BULLSEYE_SOURCES = ['deb http://snapshot.debian.org/archive/debian/20230301T000000Z bullseye main']
DPKG_LOG_LINES = '{0}/dpkg-log-lines-before-upgrade'.format(TMP_DIR)


@pytest.fixture(scope="session")
def module_setup(request, device, project_dir):
    os_upgrade_dir = join(project_dir, 'artifact', 'os-upgrade')
    os.makedirs(os_upgrade_dir, exist_ok=True)

    def module_teardown():
        device.run_ssh('journalctl > {0}/os-upgrade.journalctl.log'.format(TMP_DIR), throw=False, retries=SSH_RETRIES)
        device.run_ssh('journalctl -u platform-os-upgrade > {0}/os-upgrade.unit.log'.format(TMP_DIR), throw=False, retries=SSH_RETRIES)
        device.run_ssh('cp /var/log/dpkg.log {0}/dpkg.log'.format(TMP_DIR), throw=False, retries=SSH_RETRIES)
        device.run_ssh('systemctl --failed --no-legend > {0}/failed-units.log'.format(TMP_DIR), throw=False, retries=SSH_RETRIES)
        device.scp_from_device('{0}/*'.format(TMP_DIR), os_upgrade_dir)
        run('chmod -R a+r {0}'.format(os_upgrade_dir), shell=True)

    request.addfinalizer(module_teardown)


def os_status(device):
    output = device.run_ssh('snap run platform.cli os status 2>>{0}/os-status.log'.format(TMP_DIR), retries=SSH_RETRIES)
    return json.loads(output.strip().splitlines()[-1])


def ssh_server_state(device):
    return device.run_ssh("dpkg-query -W -f='\\${db:Status-Abbrev}' openssh-server", throw=True).strip()


def package_version(device, name):
    return device.run_ssh("dpkg-query -W -f='\\${{Version}}' {0}".format(name), throw=True).strip()


def cut_off_apt(device, name, sources):
    path = '{0}/{1}.list'.format(TMP_DIR, name)
    device.run_ssh('rm -f {0}'.format(path), throw=True)
    for line in sources:
        device.run_ssh("echo '{0}' >> {1}".format(line, path), throw=True)
    apt = 'DEBIAN_FRONTEND=noninteractive apt-get -y -o Dpkg::Options::=--force-confold -o Acquire::Check-Valid-Until=false -o Acquire::Retries=5 -o Dir::Etc::SourceList={0} -o Dir::Etc::SourceParts=/nonexistent'.format(path)
    device.run_ssh('{0} update'.format(apt), throw=True)
    return apt


def test_start(module_setup, device):
    device.run_ssh('date', retries=100, throw=True)
    device.run_ssh('mkdir -p {0}'.format(TMP_DIR), throw=True)
    device.scp_to_device(DIR, '/', throw=True)
    device.run_ssh('/test/install-snapd.sh', throw=True)
    device.run_ssh('mkdir -p /etc/syncloud', throw=True)
    device.scp_to_device(join(DIR, 'id.cfg'), '/etc/syncloud', throw=True)


def test_install(device_host, app_archive_path):
    local_install(device_host, DEVICE_PASSWORD, app_archive_path)


def test_keyring_as_old_as_the_first_images(device, project_dir):
    local = join(project_dir, 'artifact', OLD_KEYRING)
    urllib.request.urlretrieve(OLD_KEYRING_URL, local)
    with open(local, 'rb') as f:
        assert hashlib.sha256(f.read()).hexdigest() == OLD_KEYRING_SHA256
    device.scp_to_device(local, TMP_DIR, throw=True)
    os.remove(local)
    device.run_ssh('dpkg --purge --force-depends debian-archive-keyring', throw=True)
    device.run_ssh('dpkg -i {0}/{1}'.format(TMP_DIR, OLD_KEYRING), throw=True)
    keys = device.run_ssh('ls /etc/apt/trusted.gpg.d', throw=True)
    assert 'buster' in keys, keys
    assert 'bullseye' not in keys, keys


def test_ssh_upgrade_cut_off_mid_hop(device):
    buster = cut_off_apt(device, 'buster', BUSTER_SOURCES)
    device.run_ssh('{0} install --only-upgrade debian-archive-keyring'.format(buster), throw=True)
    bullseye = cut_off_apt(device, 'bullseye', CUT_OFF_BULLSEYE_SOURCES)
    dependencies = '{0}/ssh-dependencies'.format(TMP_DIR)
    device.run_ssh("{0} -s install --only-upgrade --no-remove openssh-server openssh-client openssh-sftp-server | grep '^Inst ' | grep -v '^Inst openssh-' | grep -v '^Inst runit-helper ' | cut -d' ' -f2 > {1}".format(bullseye, dependencies), throw=True)
    listed = device.run_ssh('cat {0}'.format(dependencies), throw=True)
    assert 'libcrypt1' in listed.split(), listed
    assert 'runit-helper' not in listed.split(), listed
    device.run_ssh('xargs env {0} install --no-remove debian-archive-keyring < {1}'.format(bullseye, dependencies), throw=True)
    device.run_ssh('{0} install --no-remove runit-helper'.format(bullseye), throw=True)
    device.run_ssh('rm {0}'.format(RUNIT_HELPER), throw=True)
    device.run_ssh('cd {0} && {1} download lsb-base'.format(TMP_DIR, bullseye), throw=True)
    device.run_ssh("cd {0} && rm -rf lsb-base && dpkg-deb -R lsb-base_*.deb lsb-base && sed -i 's/^Version: .*/Version: {1}/' lsb-base/DEBIAN/control && dpkg-deb -b lsb-base lsb-base-foreign.deb && dpkg -i lsb-base-foreign.deb && rm -rf lsb-base lsb-base_*.deb lsb-base-foreign.deb".format(TMP_DIR, FOREIGN_LSB_BASE), throw=True)
    device.run_ssh("echo '# changed' >> {0}".format(LSB_INIT_FUNCTIONS), throw=True)
    device.run_ssh('cd {0} && {1} download openssh-server={2}'.format(TMP_DIR, bullseye, CUT_OFF_SSH_SERVER), throw=True)
    device.run_ssh('dpkg --unpack {0}/openssh-server_*.deb && rm {0}/openssh-server_*.deb && systemctl restart ssh'.format(TMP_DIR), throw=True)
    device.run_ssh("sed -i '/^Package: openssh-server\\$/,/^\\$/s/^Status: install ok unpacked\\$/Status: install reinstreq half-configured/' /var/lib/dpkg/status", throw=True)
    device.run_ssh('wc -l < /var/log/dpkg.log > {0}'.format(DPKG_LOG_LINES), throw=True)
    assert ssh_server_state(device) == 'iFR'
    assert package_version(device, 'runit-helper') == BULLSEYE_RUNIT_HELPER
    assert device.run_ssh('test -e {0} && echo present || echo absent'.format(RUNIT_HELPER), throw=True).strip() == 'absent'
    assert package_version(device, 'lsb-base') == FOREIGN_LSB_BASE
    assert package_version(device, 'openssh-server') == CUT_OFF_SSH_SERVER
    assert package_version(device, 'openssh-client').startswith(BUSTER_SSH)
    assert package_version(device, 'debian-archive-keyring') == BULLSEYE_KEYRING
    output = device.run_ssh('dpkg --configure -a 2>&1; echo exit=\\$?', throw=False)
    assert 'exit=1' in output, output
    assert 'openssh-server depends on openssh-client (= {0})'.format(CUT_OFF_SSH_SERVER) in output, output


def test_buster_offers_bookworm(device):
    status = os_status(device)
    assert status['release']['codename'] == 'buster', status
    assert status['target'] == 'bookworm', status
    assert status['upgrading'] is False, status
    assert status['reboot_pending'] is False, status


def test_upgrade(device):
    device.run_ssh('snap run platform.cli os upgrade', throw=True)
    deadline = time.time() + UPGRADE_TIMEOUT
    status = os_status(device)
    while status['upgrading']:
        assert time.time() < deadline, status
        time.sleep(30)
        status = os_status(device)
    assert status['release']['codename'] == 'bookworm', device.run_ssh('journalctl -u platform-os-upgrade | tail -50')
    assert status['release']['pretty_name'] == 'Debian GNU/Linux 12 (bookworm)', status
    assert 'target' not in status, status
    assert status['reboot_pending'] is True, status


def test_ssh_server_reinstalled_first(device):
    log = device.run_ssh('journalctl -u platform-os-upgrade', throw=True)
    assert 'reinstalling openssh-server' in log, log[-3000:]
    assert 'openssh-server={0} not in buster, trying bullseye'.format(CUT_OFF_SSH_SERVER) in log, log[-3000:]
    assert 'debian-archive-keyring {0} is already the newest version'.format(BULLSEYE_KEYRING) in log, log[-3000:]
    assert 'openssh-server={0} not in bullseye, reinstalling its newer version {1}'.format(CUT_OFF_SSH_SERVER, BULLSEYE_SSH_SERVER) in log, log[-3000:]
    assert 'runit-helper is installed but its files are damaged' in log, log[-3000:]
    assert 'lsb-base is installed but its files are damaged' in log, log[-3000:]
    assert 'leaving damaged lsb-base to the upgrade' in log, log[-3000:]
    assert 'unpacking missing dependencies openssh-client runit-helper' in log, log[-3000:]
    assert ssh_server_state(device) == 'ii'


def test_ssh_restarts_right_after_its_upgrade(device):
    before = int(device.run_ssh('cat {0}'.format(DPKG_LOG_LINES), throw=True).strip())
    log = device.run_ssh("tail -n +{0} /var/log/dpkg.log | grep -E ' (upgrade|configure) openssh-server:'".format(before + 1), throw=True)
    upgraded = None
    windows = []
    for line in log.splitlines():
        if ' openssh-server:' not in line:
            continue
        fields = line.split()
        moment = datetime.strptime(fields[0] + ' ' + fields[1], '%Y-%m-%d %H:%M:%S')
        if fields[2] == 'upgrade':
            upgraded = moment
        if fields[2] == 'configure' and upgraded is not None:
            windows.append((moment - upgraded).total_seconds())
            upgraded = None
    assert len(windows) == 2, log
    assert max(windows) <= SSH_WINDOW_SECONDS, '{0}\n{1}'.format(windows, log)


def test_platform_survives(device):
    services = ['api', 'backend', 'authelia', 'caddy', 'openldap']
    for service in services:
        state = device.run_ssh('systemctl is-active snap.platform.{0}'.format(service), throw=False).strip()
        assert state == 'active', '{0}: {1}'.format(service, state)


def test_snapd_still_works(device):
    output = device.run_ssh('snap list platform', throw=True)
    assert 'platform' in output, output


def test_sources_are_bookworm(device):
    sources = device.run_ssh('cat /etc/apt/sources.list', throw=True)
    assert 'bookworm' in sources, sources
    assert 'buster' not in sources and 'bullseye' not in sources, sources


def test_no_upgrade_left(device):
    output = device.run_ssh('snap run platform.cli os upgrade', throw=False)
    assert 'has no upgrade' in output, output
