package org.art.db.storage;

import java.io.Closeable;
import java.io.File;
import java.io.FileInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ConcurrentMap;

import org.apache.commons.io.FileUtils;
import org.art.db.common.Comparison;
import org.art.db.common.DBNull;
import org.art.db.common.DBRuntimeException;
import org.art.db.common.Document;
import org.art.db.common.DocumentSet;
import org.art.db.common.Key;
import org.art.db.common.LogEntry;
import org.art.db.common.Scheduler;
import org.art.db.common.Shape;
import org.art.db.common.LogEntry.Operation;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import com.fasterxml.jackson.databind.ObjectMapper;
import com.github.benmanes.caffeine.cache.Cache;
import com.github.benmanes.caffeine.cache.Caffeine;

public class TableManager implements Closeable{
	private static final Logger logger = LoggerFactory.getLogger(TableManager.class);
	
	private final Table table;
	private final String tableName;
	private final File metadataFile;
	private final List<IndexInfo> indexInfo;
	private final ConcurrentMap<String, Index> indices = new ConcurrentHashMap<>();
	private final LockManager<Key> primaryKeyLockManager = new LockManager<>();
	private final LockManager<Key> alternateKeyLockManager = new LockManager<>();
	public final File logFile;
	public final LogOutputStream log;
	private boolean checkConstraints;
	
	
	
	private Metadata metadata;
	
	private final Cache<Key, Long> timestamps = Caffeine.newBuilder().maximumSize(1000).build();
	
	public TableManager(String tableName) throws Exception {
		this.tableName = tableName;
		this.metadataFile = DBFiles.getMetadata(tableName);
		this.metadata = metadataFile.exists() ? new ObjectMapper().readValue(metadataFile, Metadata.class) : new Metadata(tableName);
		this.indexInfo = metadata.getIndices();
		this.logFile = DBFiles.getTableLog(tableName);
		this.log = new LogOutputStream(this.logFile);
		
		for (IndexInfo info : this.indexInfo) {
			String name = info.getName();
			File indexFile = DBFiles.getIndex(tableName, name);
			Index index = info.isFulltext() ? new FullTextIndex(indexFile, name) : new Index(indexFile, name, info.isUnique());
			
			this.indices.put(name, index);
		}
		
		File[] logs =  DBFiles.listTableLogs(tableName);
		
		this.table = new Table(tableName, this.indices);
				
		// If there are any logs for this table then apply them.  If this is a 
		// queue then apply the oldest logs immediately and apply the rest in the
		// background.  Logs for queues can be very large.  By applying the
		// newer logs in the background, we allow the server to come up more quickly.
		
		int maxImmediate = Integer.parseInt(Environment.getInstance().getPropertyWithDefault("org.art.db.queueRecovery"));
		
		if (logs != null) {
			List<File> list = Arrays.asList(logs);
			
			logger.info("Create table " + tableName + " logs " + list);
			
			Collections.sort(list, (a, b) -> a.getName().compareTo(b.getName()));
			
			List<File> recoverImmediately;
			List<File> deferred;
			
			if (this.metadata.isQueue() && list.size() > maxImmediate) {
				recoverImmediately = list.subList(0, maxImmediate);
				deferred = list.subList(maxImmediate, list.size());
			} else {
				recoverImmediately = list;
				deferred = Collections.emptyList();
			}

			for (File file : recoverImmediately) {
				if (file.length() != 0) {
					this.applySnapshot(new FileInputStream(file), false, file);
					
					byte[] bytes = FileUtils.readFileToByteArray(file);
					Broadcaster.getInstance().broadcast("/db/propagate?table=" + tableName, bytes);
				} 
			}
			
			if (!deferred.isEmpty()) {
				logger.info("background " + list.size() + " def " + deferred.size() + " immediate " + recoverImmediately.size());
				Scheduler.DEFAULT.submit(() -> this.applyInBackground(deferred));
			}
		}
		
		for (IndexInfo info : this.indexInfo) {
			if (!info.isBuilt()) {
				Scheduler.DEFAULT.submit(() -> this.buildIndex(info.getName()));
			}
		}
		
		this.checkConstraints = true;
	}
	
	private void applyInBackground(List<File> files) {
		for (File file : files) {
			if (file.length() != 0) {
				try {
					this.applySnapshot(new FileInputStream(file), false, file);
					
					byte[] bytes = FileUtils.readFileToByteArray(file);
					Broadcaster.getInstance().broadcast("/db/propagate", bytes);
				} catch (Exception exc) {

				}
			} 
		}
	}
	
	public void applySnapshot(InputStream stream, boolean checkTimestamps, File file) {
		try (LogInputStream log = new LogInputStream(stream)) {
			LogEntry entry;
			
			while ((entry = (LogEntry)log.read()) != null) {
				this.applySnapshot(entry, checkTimestamps);
			}
		} catch (Exception exc) {
			MetricsLogger.getInstance().logAlert("There was an error recovering the log");
			logger.error("There was an exception recovering the log " + exc.getMessage());
			exc.printStackTrace();
		} 
		
	}
	
	public void applySnapshot(LogEntry entry, boolean checkTimestamps) {
		

		if (checkTimestamps) {
			Long localTimestamp = this.timestamps.getIfPresent(entry.getKey());
			long remoteTimestamp = entry.getTimestamp();

			if (localTimestamp != null && localTimestamp >= remoteTimestamp) {
				return;
			}
		}

		try {
			switch (entry.getOp()) {
			case INSERT:
				this.insert(entry.getDocument(), false, false);
				break;
			case REMOVE:
				this.remove(this.table.get(entry.getKey()), false, false);
				break;
			case UPDATE:
				this.update(this.table.get(entry.getKey()), entry.getDocument(), false, false);
				break;
			case UPSERT:
				if (this.table.get(entry.getKey()) == null) {
					this.insert(entry.getDocument(), false, false);
				} else {
					logger.info("upset update");
				}
				break;
			default:
				logger.info("bad op " + entry);
				break;
			}
		} catch (DBRuntimeException exc) {
			if (!exc.getMessage().startsWith("Duplicate")) {
				MetricsLogger.getInstance().logAlert("There was an db error recovering a log entry");
				logger.error("There was an exception recovering a log entry " + exc.getMessage() + " " + entry + " check " + checkTimestamps);
				exc.printStackTrace();
			}
		} catch (Exception exc) {
			MetricsLogger.getInstance().logAlert("There was an error recovering a log entry");
			logger.error("There was an exception recovering a log entry " + exc.getMessage() + " " + entry + " check " + checkTimestamps);
			exc.printStackTrace();
		}

	}

	public void buildIndex(String name)  {
		try {
			this.metadata = Metadata.getMetadata(this.tableName);
			
			if (!this.indices.containsKey(name)) {
				IndexInfo info = this.metadata.getIndex(name);
				File file = DBFiles.getIndex(this.tableName, name);
				Index index = info.isFulltext() ? new FullTextIndex(file, name): new Index(file, name, info.isUnique());

				this.indices.put(name, index);
				this.indexInfo.add(info);
			}
			
			if (this.table == null) {
				return;
			}
			this.indices.get(name).buildIndex(this.table, metadata);
		} catch (Exception exc) {
			logger.error("There was an error building the index for " + name + " " + exc.getMessage());
			MetricsLogger.getInstance().logAlert("There was an error building the index for " + name);
		}
	}
		
	private Key buildKey(Document doc, List<String> names) {
		List<Comparable<?>> keys = new ArrayList<>();
		
		for (String name : names) {
			Comparable<?>  value = (Comparable<?>)doc.get(name);
			
			keys.add(value == null ? new DBNull() : value);
		}
		
		return new Key(keys);
	}
	
	private void checkForDuplicateKey(IndexInfo info, Document doc) throws Exception {		
		Index index = this.indices.get(info.getName());
		
		Key indexKey = this.buildKey(doc, info.getFields());
		
		this.alternateKeyLockManager.writeLock(new Key(info.getName(), indexKey));
		
		if (index.get(indexKey) != null) {
			throw new DBRuntimeException("Duplicate value for " + info.getName());
		}
	}
	
	public void checkWriteLock(Document doc) {
		this.primaryKeyLockManager.checkWriteLock(this.buildKey(doc, metadata.getPrimaryKeyFields()));
	}
	
	
	public void flush() {
		this.table.flush();
	}
	
	public Document get(Key key) throws Exception {
		return this.table.get(key);
	}
	
	public long getDocumentCount() {
		return this.table.getDocumentCount();
	}
	
	public List<Key> getAllKeys(String indexName, Comparison comp, Key key) throws Exception {
		return this.indices.get(indexName).getAllKeys(comp, key);
	}
	
	public List<Key> getAll(String indexName, Shape shape) throws Exception {
		return this.indices.get(indexName).getAll(shape);
	}
	
	public List<Key> getAll(String indexName, Comparison comp, Key key) throws Exception {
		return this.indices.get(indexName).getAll(comp, key);
	}
	
	public List<Key> getAllBetween(String indexName, Key first, Key last) throws Exception {
		return this.indices.get(indexName).getAllBetween(first, last);
	}
	
	public Document getDocument(Key key, boolean lock) throws Exception {
		
		if (lock) {
			this.primaryKeyLockManager.writeLock(key);
		}
		
		Document doc = this.table.get(key);
		
		if (doc != null) {
			doc.setKey(key);
		}
		
		return doc;
	}
	
	public DocumentSet getDocuments(String indexName, Comparison comp, Key key) throws Exception {
		DocumentSet set = new DocumentSet();
		
		for (Key primaryKey :  this.getAll(indexName, comp, key)) {
			set.add(this.getDocument(primaryKey, false));
		}
		
		return set;
	}
	
	public int getSelectivity(String indexName) {
		return this.indices.get(indexName).getSelectivity();
	}
	
	public DocumentSet getLeased() {
		if (!this.metadata.isQueue()) {
			throw new DBRuntimeException("The lease() function is only supported for queue tables");
		}
		return this.table.getLeased();
	}
	
	public DocumentSet getLeasedBy(String owner) {
		if (!this.metadata.isQueue()) {
			throw new DBRuntimeException("The lease() function is only supported for queue tables");
		}
		return this.table.getLeasedBy(owner);
	}
	
	public DocumentSet getUnleased() {
		if (!this.metadata.isQueue()) {
			throw new DBRuntimeException("The lease() function is only supported for queue tables");
		}
		return this.table.getUnleased();
	}
	
	
	public Metadata getMetadata() {
		return this.metadata;
	}
	
	public void insert(Document doc, boolean propagate, boolean log) throws Exception {
		try {
			Key primaryKey = this.buildKey(doc, this.metadata.getPrimaryKeyFields());

			if (this.checkConstraints) {
				this.primaryKeyLockManager.writeLock(primaryKey);
				
				Document old = this.table.get(primaryKey);
				
				if (old != null) {
					throw new DBRuntimeException("Duplicate primary key " + primaryKey);
				}

				for (int idx = 0; idx < this.indexInfo.size(); idx++) {
					IndexInfo info = this.indexInfo.get(idx);

					if (info.isUnique()) {
						this.checkForDuplicateKey(info, doc);
					}
				}
			}
			
			this.log(Operation.INSERT,  primaryKey, doc, propagate, log);
			
			this.timestamps.put(primaryKey, System.currentTimeMillis());
			this.table.insert(primaryKey, doc, propagate, log);
			
			for (IndexInfo info : this.indexInfo) {
				Index index = this.indices.get(info.getName());
				
				index.insert(this.buildKey(doc, info.getFields()), primaryKey);
			}
		} finally {
			this.alternateKeyLockManager.unlockAll();
		}
		
	}
	
	public boolean isQueue() {
		return this.metadata.isQueue();
	}
	
	public DocumentSet lease(String owner, long timeout) {
		if (!this.metadata.isQueue()) {
			throw new DBRuntimeException("The lease() function is only supported for queue tables");
		}
		return this.table.lease(owner, timeout);
	}
	
	public DocumentSet leaseByKey(List<Comparable<?>> keys, String owner, long timeout) {
		if (!this.metadata.isQueue()) {
			throw new DBRuntimeException("The lease() function is only supported for queue tables");
		}		
		return this.table.leaseByKey(new Key(keys), owner, timeout);
	}
	
	public void remove(Document doc, boolean propagate, boolean log) throws Exception {
		Key primaryKey = this.buildKey(doc, this.metadata.getPrimaryKeyFields());
		
		this.log(Operation.REMOVE, primaryKey, null, propagate, log);
		
		this.timestamps.put(primaryKey, System.currentTimeMillis());
		this.table.remove(primaryKey, propagate, log);
		
		for (IndexInfo info : this.indexInfo) {
			Index index = this.indices.get(info.getName());
			
			index.remove(this.buildKey(doc, info.getFields()), primaryKey);
		}
	}
	
	public DocumentSet renewLease(Comparable<?> key, String owner, long timeout) {
		return this.table.renewLease(new Key(key), owner, timeout);
	}
	
	protected void log(Operation op, Key key, Document value, boolean propagate, boolean log) throws Exception {

		LogEntry entry = new LogEntry(op, key, value, System.currentTimeMillis(), propagate);

		if (log) {
			this.log.write(entry);
		}
	}
	
	public void mergeAll() {
		this.table.mergeAll();
	}
	
	public void unlockPrimaryKey(Key key) {
		this.primaryKeyLockManager.unlock(key);
	}
	
	public void unlockPrimaryKey(Document doc) {
		this.primaryKeyLockManager.unlock(this.buildKey(doc, this.metadata.getPrimaryKeyFields()));
	}
	
	
	public void unlockAllPrimaryKeys(DocumentSet set) {
		for (Document doc : set) {
			unlockPrimaryKey(doc);
		}
	}
	
	public void update(Document oldDoc, Document newDoc, boolean propagate, boolean log) throws Exception {
		try {
			Key primaryKey = this.buildKey(newDoc, this.metadata.getPrimaryKeyFields());

			if (this.checkConstraints) {
				for (int idx = 0; idx < this.indexInfo.size(); idx++) {
					IndexInfo info = this.indexInfo.get(idx);
					Key oldKey = this.buildKey(oldDoc, info.getFields());
					Key newKey = this.buildKey(newDoc, info.getFields());
					
					if (info.isUnique() && !oldKey.equals(newKey)) {
						this.checkForDuplicateKey(info, newDoc);
					}
				}	
			}
			this.log(Operation.UPDATE,  primaryKey, newDoc, propagate, log);
			
			this.timestamps.put(primaryKey, System.currentTimeMillis());
			this.table.update(primaryKey, newDoc, propagate, log);			
						
			for (IndexInfo info : this.indexInfo) {
				Index index = this.indices.get(info.getName());
				
				index.update(this.buildKey(oldDoc, info.getFields()), this.buildKey(newDoc, info.getFields()), primaryKey);
			}
		} finally {
			this.alternateKeyLockManager.unlockAll();
		}
	}
		
	public boolean isCheckConstraints() {
		return checkConstraints;
	}

	public void setCheckConstraints(boolean checkConstraints) {
		this.checkConstraints = checkConstraints;
	}

	public void setMetadata(Metadata info) throws Exception {
		this.metadata = info;
		new ObjectMapper().writeValue(this.metadataFile, info);
	}
	
	@Override
	public void close() throws IOException {
		if (DBFiles.getTableDirectory(this.tableName).exists()) {
			this.table.close();

			for (Map.Entry<String, Index> entry : this.indices.entrySet()) {
				entry.getValue().close();
			}
		}
	}
	
	public void crash() throws Exception {
		this.log.close();
		this.table.crash();
	}
}
