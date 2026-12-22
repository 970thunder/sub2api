package top.hyper99.hyconsole;
import android.app.*;
import android.content.*;
import android.os.IBinder;
import java.util.concurrent.*;
public final class LiveService extends Service {
 private ScheduledExecutorService timer;
 static volatile boolean running;
 @Override public IBinder onBind(Intent i){return null;}
 @Override public int onStartCommand(Intent intent,int flags,int id){
  if(running)return START_NOT_STICKY;
  startForeground(733,Data.notice(this,true));
  running=true;
  timer=Executors.newSingleThreadScheduledExecutor();
  timer.scheduleWithFixedDelay(()->{
   try{Data.sync(this);}catch(SecurityException denied){stopSelf();}catch(Exception ignored){}
  },0,15,TimeUnit.SECONDS);
  timer.schedule(this::finishSession,60,TimeUnit.MINUTES);
  return START_NOT_STICKY;
 }
 private void finishSession(){stopSelf();}
 @Override public void onTimeout(int id,int type){stopSelf();}
 @Override public void onDestroy(){running=false;if(timer!=null)timer.shutdownNow();super.onDestroy();}
}
