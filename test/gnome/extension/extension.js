// Drives the tray menu with a real pointer, like a user would. Writes what the
// menu shows to $OUT/log.txt and screenshots to $OUT/frames.
import Clutter from 'gi://Clutter';
import Gio from 'gi://Gio';
import GLib from 'gi://GLib';
import Shell from 'gi://Shell';
import * as Main from 'resource:///org/gnome/shell/ui/main.js';

const OUT = GLib.getenv('OUT');
const STEPS = JSON.parse(GLib.getenv('STEPS'));

const sleep = ms => new Promise(resolve =>
    GLib.timeout_add(GLib.PRIORITY_DEFAULT, ms, () => (resolve(), GLib.SOURCE_REMOVE)));

function write(line) {
    const stream = Gio.File.new_for_path(`${OUT}/log.txt`).append_to(Gio.FileCreateFlags.NONE, null);
    stream.write_all(new TextEncoder().encode(`${line}\n`), null);
    stream.close(null);
}

export default class Walkthrough {
    enable() {
        Main.sessionMode.hasOverview = false;
        Main.messageTray.bannerBlocked = true;
        this._run().then(() => write('DONE')).catch(e => write(`FAILED ${e}\n${e.stack}`));
    }

    disable() {}

    async _run() {
        const seat = Clutter.get_default_backend().get_default_seat();
        this._pointer = seat.create_virtual_device(Clutter.InputDeviceType.POINTER_DEVICE);
        this._position = [450, 300];
        this._frame = 0;
        await this._waitForIndicator();
        await sleep(3000);
        // The first click dismisses the overview that GNOME shows at login.
        this._recording = false;
        await this.open();
        await this.close();
        await sleep(1000);
        this._recording = true;
        for (const [action, ...args] of STEPS)
            await this[action](...args);
    }

    async _waitForIndicator() {
        for (let i = 0; i < 80; i++) {
            const found = Object.entries(Main.panel.statusArea).find(([name]) => name.startsWith('appindicator'));
            if (found?.[1]._label) {
                this._indicator = found[1];
                return;
            }
            await sleep(250);
        }
        throw new Error('no tray icon appeared');
    }

    // The file name holds how long to show the frame, in ms.
    async shot(ms) {
        if (!this._recording)
            return;
        this._frame++;
        const name = `${String(this._frame).padStart(4, '0')}_${ms}.png`;
        const stream = Gio.File.new_for_path(`${OUT}/frames/${name}`).replace(null, false, 0, null);
        await new Promise((resolve, reject) => new Shell.Screenshot().screenshot(true, stream, (o, result) => {
            try {
                resolve(o.screenshot_finish(result));
            } catch (e) {
                reject(e);
            }
        }));
        stream.close(null);
    }

    async _click(actor, ms) {
        // Long submenus scroll.
        const scroll = actor.get_parent()?.get_parent();
        if (scroll?.vadjustment) {
            scroll.vadjustment.value = Math.max(0, actor.allocation.y2 - scroll.vadjustment.page_size);
            await sleep(150);
        }
        const [x0, y0] = this._position;
        const [left, top] = actor.get_transformed_position();
        const [width, height] = actor.get_transformed_size();
        const x = left + Math.min(width / 2, 90), y = top + height / 2;
        for (let t = 0.25; t <= 1; t += 0.25) {
            this._pointer.notify_absolute_motion(GLib.get_monotonic_time(), x0 + (x - x0) * t, y0 + (y - y0) * t);
            await sleep(30);
            await this.shot(60);
        }
        this._position = [x, y];
        await this.shot(250);
        for (const state of [Clutter.ButtonState.PRESSED, Clutter.ButtonState.RELEASED]) {
            this._pointer.notify_button(GLib.get_monotonic_time(), Clutter.BUTTON_PRIMARY, state);
            await sleep(40);
        }
        await sleep(700);
        await this.shot(ms);
    }

    _items(menu) {
        return menu._getMenuItems().filter(item => item.visible);
    }

    _find(menu, text) {
        const item = this._items(menu).find(i => i.label?.text.includes(text));
        if (!item)
            throw new Error(`no "${text}" among ${this._items(menu).map(i => i.label?.text)}`);
        return item;
    }

    async open() {
        if (!this._indicator.menu.isOpen)
            await this._click(this._indicator, 1000);
    }

    async close() {
        this._indicator.menu.close(false);
        await sleep(300);
    }

    // Clicks an item, or an item in a submenu.
    async choose(...labels) {
        await this.open();
        let menu = this._indicator.menu;
        for (const label of labels) {
            const item = this._find(menu, label);
            await this._click(item, 900);
            menu = item.menu;
        }
    }

    wait(ms) {
        return sleep(ms);
    }

    // Tells the script around GNOME Shell to do something, such as restart the app.
    async signal(name) {
        write(`SIGNAL ${name}`);
        await sleep(3000);
        await this._waitForIndicator();
    }

    async describe(title) {
        await this.open();
        await sleep(300);
        write(`\n== ${title}\nTop bar: ${this._indicator._label.text}`);
        for (const item of this._items(this._indicator.menu)) {
            const chosen = item.menu && this._items(item.menu).filter(i => i._ornament > 0).map(i => i.label.text);
            const mark = item._ornament > 0 && !item.menu ? ' [x]' : '';
            write(`  ${item.label?.text || '---'}${mark}${chosen ? `: ${chosen.join(', ')}` : ''}`);
        }
    }

    windows(title) {
        write(`\n== ${title}\nWindows: ${global.get_window_actors().map(a => a.meta_window.get_wm_class()).join(', ')}`);
    }
}
