package top.hyper99.hyconsole;
import android.app.job.*;
public final class SyncJob extends JobService {
 @Override public boolean onStartJob(JobParameters p){
  new Thread(()->{try{Data.sync(this);}catch(Exception ignored){}finally{jobFinished(p,false);}}).start();return true;
 }
 @Override public boolean onStopJob(JobParameters p){return false;}
}
