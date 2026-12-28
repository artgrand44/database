package org.art.db.tests;

import org.art.db.client.Client;
import org.art.db.common.DocumentSet;
import org.art.db.common.Location;
import org.assertj.core.api.Assertions;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.opentest4j.AssertionFailedError;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

public class GEOTest  extends BaseIntegrationTest {
	private static final Logger logger = LoggerFactory.getLogger(DAOTest.class);
	
	static interface Query {
		Iterable<Item> call(String key) throws Exception;
	}
	
	
	private Client client;
	
	public GEOTest() {
		
	}

	@BeforeEach
	public void beforeEach() throws Exception  {
		TestAdapter.getInstance().startPrimary("./application.properties");
		
		this.client = TestAdapter.getInstance().getClusterClient("admin", "admin").batch(false);
		
	}
	
	private void load() throws Exception {
		String drop = "drop table if exists GEO";
		String create = "CREATE TABLE GEO (id  varchar(255) NOT NULL PRIMARY KEY, hash Location NOT NULL, status varchar(255))";
		String createIndex = "CREATE INDEX name ON GEO(hash)";
		
		client.execute(drop);
		client.execute(create);
		client.execute(createIndex);
		
	}
	
	private void insert(String id, String status, Location location) throws Exception {
		client.execute("insert into GEO (id, hash, status) values (?, ?, ?)", id, location, status);		
	}
	
	private void insert(String id, String status, double lattitude, double longitude) throws Exception {
		client.execute("insert into GEO (id, hash, status) values (?, Location(?, ?), ?)", id, lattitude, longitude, status);		
	}
	static double milesToLattidude(double miles) {
		return miles / 69.0;
	}
	
	@Test
	public void test() {
		logger.info("StartGEOTest");

		try {
			this.load();
						
			insert("rosegarden", "available", new Location(38.727728, -121.270624));
			insert("oliveGarden", "closed", new Location(38.770871, -121.26515));
			insert("deli", "available", new Location(40.7641,  -73.9813)); 
			insert("panda", "available", 38.7503,  -121.308);
			double local = milesToLattidude(5);
			
			DocumentSet set = client.executeQuery("select id from GEO where status = 'available' and inbox(hash, 38.7554, -121.3229, ?)", local);
			Assertions.assertThat(set.size() == 2).isTrue();
		} catch (AssertionFailedError exc) {
			throw exc;
		} catch (Exception exc) {
			exc.printStackTrace();
			Assertions.fail(exc.getMessage());
		}		
	}			
}
