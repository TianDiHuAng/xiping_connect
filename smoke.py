"""Exercise the packaged Windows app and the optional synthetic-screen fixture."""
import os
import re
import subprocess
from playwright.sync_api import sync_playwright


def check(browser, fixture):
    cmd = ['go', 'test', '-run', '^TestScreenFixture$', '-count=1', '-v', '.'] if fixture else ['dist/Qiping.exe', '-no-browser']
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, env={**os.environ, 'QIPING_FIXTURE': '1'})
    try:
        for line in proc.stdout:
            match = re.search(rb'http://127.0.0.1:\d+/#\w+', line)
            if match:
                break
        else:
            raise RuntimeError('missing startup URL')
        desktop = browser.new_page(viewport={'width': 1360, 'height': 900})
        errors = []
        desktop.on('pageerror', lambda e: errors.append(e))
        desktop.set_default_timeout(8000)
        desktop.goto(match[0].decode())
        desktop.locator('#address').select_option('127.0.0.1')
        if fixture:
            desktop.add_style_tag(content='#device{font-size:0} #device::after{content:"工作室电脑";font-size:38px}')
            desktop.screenshot(path='dist/console.png', full_page=True)
            client = browser.new_page()
            client.on('pageerror', lambda e: errors.append(e))
            client.set_default_timeout(8000)
            client.goto(proc.stdout.readline().decode().strip())
            for preauthorize in [False, True]:
                desktop.get_by_text('预授权', exact=True).click()
                desktop.click('#grantConfirm')
                desktop.wait_for_selector('#grantStatus')
                if not preauthorize:
                    desktop.click('#revoke')
                    desktop.wait_for_selector('#grantStatus', state='hidden')
                client.locator('#devices .secondary').click()
                client.wait_for_selector('#remoteFrame')
                viewer = client.frame_locator('#remoteFrame')
                if not preauthorize:
                    desktop.wait_for_selector('#accept')
                    assert not viewer.locator('#viewer').is_visible()
                    desktop.click('#accept')
                viewer.locator('canvas[width]').wait_for()
                width, height = viewer.locator('canvas').evaluate('(c)=>[c.width,c.height]')
                print('Personal viewer:', client.viewport_size, 'received', width, height)
                assert 480 <= width <= 1280 and height == width * 720 // 1280
                assert not viewer.locator('#keys').is_visible()
                if preauthorize:
                    viewer.locator('#leave').click()
                else:
                    desktop.get_by_text('结束共享', exact=True).click()
                client.wait_for_selector('#remoteFrame', state='detached')
                desktop.wait_for_selector('#idle')
            client.close()
            print('Personal mode: manual approval, revocation, one-time access, disconnect OK')
        desktop.click('#start')
        desktop.wait_for_selector('#pair')
        invite = desktop.inner_text('#url')
        assert invite.startswith('https://127.0.0.1:')
        phone = browser.new_page(viewport={'width': 390, 'height': 844}, has_touch=True, ignore_https_errors=True)
        phone.set_default_timeout(8000)
        phone.on('pageerror', lambda e: errors.append(e))
        phone.goto(invite)
        phone.fill('#code', desktop.inner_text('#pin').replace(' ', ''))
        phone.click('#submit')
        desktop.wait_for_selector('#accept')
        assert not desktop.is_checked('#control') and not desktop.is_checked('#clipboard')
        if fixture:
            desktop.click('#accept')
            phone.wait_for_selector('canvas[width="480"][height="270"]')
            assert not phone.is_visible('#keys')
            phone.click('#fit')
            phone.click('#settings')
            phone.select_option('#monitor', '1')
            phone.wait_for_selector('canvas[width="480"][height="853"]')
        desktop.click('#stop')
        phone.wait_for_selector('#submit')
        desktop.on('dialog', lambda d: d.accept())
        desktop.click('#quit')
        desktop.get_by_text('栖屏已退出', exact=False).wait_for()
        assert proc.wait(timeout=10) == 0
        assert not errors, errors
        print('Synthetic images and monitor switch OK' if fixture else 'Windows binary startup, pairing, reject and process exit OK')
    finally:
        if proc.poll() is None:
            proc.terminate()
            proc.wait(timeout=5)


with sync_playwright() as pw:
    browser = pw.chromium.launch(channel='chrome', headless=True)
    check(browser, False)
    check(browser, True)
    browser.close()
