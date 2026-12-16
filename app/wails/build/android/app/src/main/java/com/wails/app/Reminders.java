package com.wails.app;

import android.Manifest;
import android.app.AlarmManager;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Build;
import android.util.Log;

import androidx.core.app.NotificationCompat;
import androidx.core.app.NotificationManagerCompat;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.Collections;
import java.util.HashSet;
import java.util.Set;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

/**
 * Notifications while the app is closed (decision 0093). Go plans them
 * (nativePlan): what to post now and what later. Each later one becomes an
 * alarm; ReminderReceiver posts it when the alarm goes off and tells Go
 * (nativeShown). A plan replaces the alarms of the last one. Plans are made
 * when the app leaves the screen, after each background sync, when the
 * app's data or settings change, every 12 hours and after a reboot.
 */
public final class Reminders {
    private static final String TAG = "LifeReminders";
    static final String CHANNEL = "reminders";
    static final String ACTION_FIRE = "life.reminder.FIRE";
    static final String ACTION_SNOOZE = "life.reminder.SNOOZE"; // services.ActionSnooze
    static final String ACTION_DONE = "life.reminder.DONE";     // services.ActionDone
    static final String ACTION_PLAN = "life.reminder.PLAN";
    static final String EXTRA_N = "n";
    static final String EXTRA_ROUTE = "route";

    private static final int HORIZON_MIN = 36 * 60;          // a plan's alarms: the next 36 hours
    private static final long REPLAN_MS = 12L * 3600 * 1000; // well within the horizon
    private static final long RETRY_MS = 15L * 60 * 1000;    // after a failed plan
    private static final int MAX_ALARMS = 200;               // Android allows 500 per app
    private static final String PREFS = "life_reminders";
    private static final String PREF_ALARMS = "alarms";

    static {
        System.loadLibrary("wails");
    }

    private static native String nativePlan(String filesDir, int horizonMinutes);
    private static native String nativeShown(String filesDir, String id);
    private static native String nativeAction(String filesDir, String notificationJson, String action);

    /** One thread for plans and alarms, so a reminder is never posted twice. */
    private static final ExecutorService EXEC = Executors.newSingleThreadExecutor();

    private Reminders() {}

    /** Plans in the background. */
    public static void plan(Context ctx) {
        final Context app = ctx.getApplicationContext();
        EXEC.execute(() -> planNow(app));
    }

    /** Plans and waits (a background job, whose process may end after it). */
    public static void planAndWait(Context ctx) {
        final Context app = ctx.getApplicationContext();
        try {
            EXEC.submit(() -> planNow(app)).get(2, TimeUnit.MINUTES);
        } catch (Exception e) {
            Log.e(TAG, "plan", e);
        }
    }

    /** Runs work on the plans' thread; done runs after it (a receiver's finish). */
    static void run(Runnable work, Runnable done) {
        EXEC.execute(() -> {
            try {
                work.run();
            } catch (Exception e) {
                Log.e(TAG, "reminder", e);
            } finally {
                if (done != null) done.run();
            }
        });
    }

    static String dir(Context ctx) {
        return ctx.getFilesDir().getAbsolutePath();
    }

    /** Asks Go for a plan, posts what is due and replaces the alarms. Call on the plans' thread. */
    static void planNow(Context ctx) {
        if (!allowed(ctx)) {
            // A plan marks what it posts as sent: wait until the user
            // allows notifications (MainActivity plans then).
            Log.i(TAG, "notifications not allowed: no plan");
            return;
        }
        JSONObject plan;
        try {
            plan = new JSONObject(nativePlan(dir(ctx), HORIZON_MIN));
        } catch (Exception e) {
            Log.e(TAG, "plan", e);
            schedulePlan(ctx, RETRY_MS);
            return;
        }
        if (plan.has("error")) {
            Log.e(TAG, "plan: " + plan.optString("error"));
            schedulePlan(ctx, RETRY_MS);
            return;
        }
        JSONArray now = plan.optJSONArray("now");
        for (int i = 0; now != null && i < now.length(); i++) {
            post(ctx, now.optJSONObject(i));
        }

        AlarmManager am = (AlarmManager) ctx.getSystemService(Context.ALARM_SERVICE);
        SharedPreferences prefs = ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE);
        Set<String> old = new HashSet<>(prefs.getStringSet(PREF_ALARMS, Collections.<String>emptySet()));
        Set<String> set = new HashSet<>();
        JSONArray later = plan.optJSONArray("later");
        for (int i = 0; later != null && i < later.length() && set.size() < MAX_ALARMS; i++) {
            JSONObject s = later.optJSONObject(i);
            JSONObject n = s == null ? null : s.optJSONObject("n");
            if (n == null) continue;
            String id = n.optString("id");
            Intent fire = new Intent(ctx, ReminderReceiver.class)
                    .setAction(ACTION_FIRE)
                    .setData(idUri(id))
                    .putExtra(EXTRA_N, n.toString());
            PendingIntent pi = PendingIntent.getBroadcast(ctx, 0, fire,
                    PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
            setAlarm(am, s.optLong("at_ms"), pi);
            set.add(id);
        }
        for (String id : old) {
            if (set.contains(id)) continue;
            Intent fire = new Intent(ctx, ReminderReceiver.class).setAction(ACTION_FIRE).setData(idUri(id));
            PendingIntent pi = PendingIntent.getBroadcast(ctx, 0, fire,
                    PendingIntent.FLAG_NO_CREATE | PendingIntent.FLAG_IMMUTABLE);
            if (pi != null) {
                am.cancel(pi);
                pi.cancel();
            }
        }
        prefs.edit().putStringSet(PREF_ALARMS, set).apply();
        schedulePlan(ctx, REPLAN_MS);
    }

    /** An alarm went off: post its notification and tell Go. Call on the plans' thread. */
    static void fire(Context ctx, String nJson) {
        try {
            JSONObject n = new JSONObject(nJson);
            post(ctx, n);
            String err = nativeShown(dir(ctx), n.optString("id"));
            if (!err.isEmpty()) Log.e(TAG, "shown: " + err);
            Set<String> set = new HashSet<>(ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
                    .getStringSet(PREF_ALARMS, Collections.<String>emptySet()));
            if (set.remove(n.optString("id"))) {
                ctx.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putStringSet(PREF_ALARMS, set).apply();
            }
        } catch (Exception e) {
            Log.e(TAG, "fire", e);
        }
    }

    /** A notification's button: snooze or done. Call on the plans' thread. */
    static void action(Context ctx, String nJson, String action) {
        try {
            JSONObject n = new JSONObject(nJson);
            NotificationManagerCompat.from(ctx).cancel(notificationId(n.optString("id")));
            String err = nativeAction(dir(ctx), nJson, action);
            if (!err.isEmpty()) Log.e(TAG, action + ": " + err);
            planNow(ctx); // a snooze is a new alarm
        } catch (Exception e) {
            Log.e(TAG, action, e);
        }
    }

    private static Uri idUri(String id) {
        return Uri.parse("life-reminder:" + Uri.encode(id));
    }

    /** A snooze replaces its reminder's notification. */
    static int notificationId(String id) {
        if (id.startsWith("snooze:")) id = id.substring("snooze:".length());
        return id.hashCode();
    }

    /** Exact when Android allows it; otherwise as close as Doze lets it. */
    private static void setAlarm(AlarmManager am, long at, PendingIntent pi) {
        boolean exact = Build.VERSION.SDK_INT < Build.VERSION_CODES.S || am.canScheduleExactAlarms();
        if (exact && Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            am.setExactAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, pi);
        } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, pi);
        } else {
            am.setExact(AlarmManager.RTC_WAKEUP, at, pi);
        }
    }

    /** The next plan, in case nothing else asks for one. */
    private static void schedulePlan(Context ctx, long inMs) {
        AlarmManager am = (AlarmManager) ctx.getSystemService(Context.ALARM_SERVICE);
        Intent i = new Intent(ctx, ReminderReceiver.class).setAction(ACTION_PLAN);
        PendingIntent pi = PendingIntent.getBroadcast(ctx, 0, i,
                PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE);
        long at = System.currentTimeMillis() + inMs;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            am.setAndAllowWhileIdle(AlarmManager.RTC_WAKEUP, at, pi);
        } else {
            am.set(AlarmManager.RTC_WAKEUP, at, pi);
        }
    }

    static void ensureChannel(Context ctx) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return;
        NotificationManager nm = (NotificationManager) ctx.getSystemService(Context.NOTIFICATION_SERVICE);
        // Again each time: Android keeps the channel's settings and takes
        // its name and description in the phone's language (res/values-fr).
        NotificationChannel ch = new NotificationChannel(CHANNEL, ctx.getString(R.string.reminders_channel),
                NotificationManager.IMPORTANCE_HIGH);
        ch.setDescription(ctx.getString(R.string.reminders_channel_description));
        nm.createNotificationChannel(ch);
    }

    /** Whether Android lets the app post notifications. */
    static boolean allowed(Context ctx) {
        return NotificationManagerCompat.from(ctx).areNotificationsEnabled()
                && (Build.VERSION.SDK_INT < 33 || ctx.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)
                        == PackageManager.PERMISSION_GRANTED);
    }

    /** Posts a notification of the plan: {id, title, body, actions, route}. */
    static void post(Context ctx, JSONObject n) {
        if (n == null) return;
        if (!allowed(ctx)) {
            Log.w(TAG, "notifications not allowed: " + n.optString("id"));
            return;
        }
        ensureChannel(ctx);
        String id = n.optString("id");
        int nid = notificationId(id);
        Intent open = new Intent(ctx, MainActivity.class)
                .setAction(Intent.ACTION_VIEW)
                .setData(idUri(id))
                .putExtra(EXTRA_ROUTE, n.optString("route"))
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        NotificationCompat.Builder b = new NotificationCompat.Builder(ctx, CHANNEL)
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(n.optString("title"))
                .setContentText(n.optString("body"))
                .setStyle(new NotificationCompat.BigTextStyle().bigText(n.optString("body")))
                .setCategory(NotificationCompat.CATEGORY_REMINDER)
                .setPriority(NotificationCompat.PRIORITY_HIGH)
                .setAutoCancel(true)
                .setContentIntent(PendingIntent.getActivity(ctx, nid, open,
                        PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE));
        // The buttons' words come with the notification, in the app's
        // language (decision 0097); English when an older plan has none.
        JSONArray actions = n.optJSONArray("actions");
        JSONArray labels = n.optJSONArray("labels");
        for (int i = 0; actions != null && i < actions.length(); i++) {
            String a = actions.optString(i);
            String label;
            String what;
            if ("snooze".equals(a)) {
                label = "Snooze 10 min";
                what = ACTION_SNOOZE;
            } else if ("done".equals(a)) {
                label = "Done";
                what = ACTION_DONE;
            } else {
                continue;
            }
            if (labels != null && !labels.optString(i).isEmpty()) label = labels.optString(i);
            Intent bi = new Intent(ctx, ReminderReceiver.class)
                    .setAction(what)
                    .setData(idUri(id))
                    .putExtra(EXTRA_N, n.toString());
            b.addAction(0, label, PendingIntent.getBroadcast(ctx, 0, bi,
                    PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE));
        }
        try {
            NotificationManagerCompat.from(ctx).notify(nid, b.build());
        } catch (SecurityException e) {
            Log.w(TAG, "post", e);
        }
    }
}
