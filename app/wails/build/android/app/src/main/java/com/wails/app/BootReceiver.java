package com.wails.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/**
 * Sets the alarms of Life's notifications again after a reboot, an update
 * of the app, or a new time or time zone (decision 0093). Exported for
 * these system broadcasts, so it only makes a plan, whatever it is sent.
 */
public class BootReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        final Context ctx = context.getApplicationContext();
        final PendingResult pending = goAsync();
        Reminders.run(() -> Reminders.planNow(ctx), pending::finish);
    }
}
