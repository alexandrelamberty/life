package com.wails.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/**
 * The alarms and buttons of Life's notifications (decision 0093). Not
 * exported: only the app's own alarms and notifications reach it.
 */
public class ReminderReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        final Context ctx = context.getApplicationContext();
        final String action = intent.getAction() == null ? "" : intent.getAction();
        final String n = intent.getStringExtra(Reminders.EXTRA_N);
        Runnable work;
        switch (action) {
            case Reminders.ACTION_FIRE:
                work = () -> Reminders.fire(ctx, n);
                break;
            case Reminders.ACTION_SNOOZE:
                work = () -> Reminders.action(ctx, n, "snooze");
                break;
            case Reminders.ACTION_DONE:
                work = () -> Reminders.action(ctx, n, "done");
                break;
            default: // ACTION_PLAN
                work = () -> Reminders.planNow(ctx);
                break;
        }
        boolean needsN = Reminders.ACTION_FIRE.equals(action) || Reminders.ACTION_SNOOZE.equals(action)
                || Reminders.ACTION_DONE.equals(action);
        if (needsN && n == null) return;
        final PendingResult pending = goAsync();
        Reminders.run(work, pending::finish);
    }
}
